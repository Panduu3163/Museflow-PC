// Package player decodes with ffmpeg and plays the samples through oto, the
// pipeline Echo Music Desktop uses. ffmpeg runs as a child process, so a
// damaged file can end that process but never the app.
package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"

	"museflow/internal/proc"
)

const (
	SampleRate  = 48000
	Channels    = 2
	bytesPerSec = SampleRate * Channels * 2
)

// Player plays one file at a time, two while one fades into the next. All
// methods are safe to call from the UI.
type Player struct {
	ffmpeg string

	mu      sync.Mutex
	session *session
	// leaving is the song fading out under the one in session.
	leaving *session
	// next is decoded and waiting to follow; handed says it has taken over by
	// itself and nobody has been told yet.
	next   *session
	handed bool
	volume float64
	sound  Sound
	// tone is the equalizer and level asked for, read by the device's thread.
	tone atomic.Pointer[voicing]
}

// oto allows one context in a process, so the device is shared.
var (
	deviceOnce sync.Once
	device     *oto.Context
	deviceErr  error
)

type session struct {
	// path and filters are what it was decoded from and how.
	path, filters string
	cancel        context.CancelFunc
	cmd           *exec.Cmd
	ahead         *readAhead
	out           *counter
	audio         *oto.Player
	offset        time.Duration
	paused        bool
	// rate is the speed it was decoded at; gain is its share of the volume.
	rate, gain float64
	errs       *bounded
	waited     chan struct{}
}

// counter counts the bytes the device has taken, which gives the position.
type counter struct {
	r io.Reader
	// fx shapes the sound on its way through, when set.
	fx    *shaper
	n     atomic.Int64
	ended atomic.Bool

	// marks are the loudness of the sound read so far, by where it starts.
	mu    sync.Mutex
	marks []mark
}

type mark struct {
	at    int64
	level float32
}

// A tenth of a second of loudness is kept in each mark.
const meterStep = bytesPerSec / 10

// meter notes how loud the samples starting at byte at are.
func (c *counter) meter(p []byte, at int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(p) >= 2 {
		part := p[:min(len(p), meterStep)]
		var sum float64
		count := 0
		// Every eighth sample is plenty for a level.
		for i := 0; i+1 < len(part); i += 16 {
			v := float64(int16(uint16(part[i])|uint16(part[i+1])<<8)) / 32768
			sum, count = sum+v*v, count+1
		}
		if count > 0 {
			level := float32(min(1, math.Sqrt(sum/float64(count))*3.2))
			c.marks = append(c.marks, mark{at, level})
		}
		at += int64(len(part))
		p = p[len(part):]
	}
	if len(c.marks) > 600 {
		c.marks = c.marks[len(c.marks)-400:]
	}
}

// level is the loudness at a byte position.
func (c *counter) level(at int64) float32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.marks) - 1; i >= 0; i-- {
		if c.marks[i].at <= at {
			return c.marks[i].level
		}
	}
	return 0
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if c.fx != nil {
		c.fx.shape(p[:n])
	}
	c.meter(p[:n], c.n.Load())
	c.n.Add(int64(n))
	if err != nil {
		c.ended.Store(true)
	}
	return n, err
}

// bounded keeps the first few kilobytes of ffmpeg's complaints.
type bounded struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *bounded) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := 4096 - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (b *bounded) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}

// New makes a player that decodes with the ffmpeg at the given path.
func New(ffmpeg string) *Player { return &Player{ffmpeg: ffmpeg, volume: 0.6} }

// output opens the sound device once, on first use.
func output() (*oto.Context, error) {
	deviceOnce.Do(func() {
		ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate: SampleRate, ChannelCount: Channels, Format: oto.FormatSignedInt16LE,
		})
		if err != nil {
			deviceErr = fmt.Errorf("no sound output: %w", err)
			return
		}
		select {
		case <-ready:
			device = ctx
		case <-time.After(10 * time.Second):
			deviceErr = errors.New("the sound output did not become ready")
		}
	})
	return device, deviceErr
}

// userAgent is the browser that stream addresses were asked for as.
const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// remote says whether path is a stream rather than a file.
func remote(path string) bool { return strings.HasPrefix(path, "https://") }

// SetSound chooses how songs played from now on sound.
func (p *Player) SetSound(s Sound) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sound = s
	p.tone.Store(toneFor(s))
}

// DecodeArgs are the arguments that make ffmpeg write raw samples of path,
// starting at the given time and passed through filters, to its standard
// output.
func DecodeArgs(path string, at time.Duration, filters string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if remote(path) {
		// A stream may drop for a moment; carry on rather than end the song.
		args = append(args, "-user_agent", userAgent, "-reconnect", "1", "-reconnect_streamed", "1",
			"-reconnect_delay_max", "5", "-rw_timeout", "15000000")
	}
	if at > 0 {
		args = append(args, "-ss", strconv.FormatFloat(at.Seconds(), 'f', 3, 64))
	}
	args = append(args, proc.Allow(path)...)
	args = append(args, "-i", path, "-vn")
	if filters != "" {
		args = append(args, "-af", filters)
	}
	return append(args, "-f", "s16le", "-acodec", "pcm_s16le",
		"-ac", strconv.Itoa(Channels), "-ar", strconv.Itoa(SampleRate), "pipe:1")
}

// Play starts path at the given time, paused if asked. What was playing
// stops at once.
func (p *Player) Play(path string, at time.Duration, paused bool) error {
	device, err := p.ready(path)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// Already playing, having followed the last song by itself.
	if p.handed && at == 0 && !paused && p.session != nil && p.session.path == path {
		p.handed = false
		return nil
	}
	var s *session
	if at == 0 && !paused {
		s = p.takeNextLocked(path, 1)
	}
	p.stopLocked()
	if s == nil {
		if s, err = p.startLocked(device, path, at, paused, 1); err != nil {
			return err
		}
	}
	p.session = s
	return nil
}

// Preload decodes path ahead, to follow the song now playing without a gap
// when that ends; "" forgets what was made ready.
func (p *Player) Preload(path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.next != nil && p.next.path == path && p.next.filters == p.sound.Filters() {
		return nil
	}
	closeSession(p.next)
	p.next = nil
	if path == "" || p.session == nil {
		return nil
	}
	device, err := p.ready(path)
	if err != nil {
		return err
	}
	s, err := p.startLocked(device, path, 0, true, 1)
	if err != nil {
		return err
	}
	p.next = s
	go p.follow(s)
	return nil
}

// takeNextLocked starts the song made ready, if it is the one asked for.
func (p *Player) takeNextLocked(path string, gain float64) *session {
	s := p.next
	if s == nil || s.path != path || s.filters != p.sound.Filters() {
		return nil
	}
	p.next = nil
	s.paused, s.gain = false, gain
	s.audio.SetVolume(p.volume * gain)
	s.audio.Play()
	return s
}

// follow hands over to s as the playing song runs out: the app looks only a
// few times a second, which would be heard.
func (p *Player) follow(s *session) {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		p.mu.Lock()
		if p.next != s {
			p.mu.Unlock()
			return
		}
		old := p.session
		// Only a song that ran to its end without complaint: one cut short is
		// for the app to carry on.
		if old != nil && !old.paused && old.out.ended.Load() && old.out.n.Load() > 0 &&
			old.audio.BufferedSize() <= bytesPerSec/50 && old.errs.String() == "" {
			if p.takeNextLocked(s.path, 1) != nil {
				closeSession(p.leaving)
				p.leaving, p.session, p.handed = old, s, true
			}
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
	}
}

// Fade starts path while what is playing dies away over the given time.
func (p *Player) Fade(path string, over time.Duration) error {
	device, err := p.ready(path)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	old := p.session
	if old == nil || old.paused || over <= 0 {
		p.stopLocked()
		s, err := p.startLocked(device, path, 0, false, 1)
		if err != nil {
			return err
		}
		p.session = s
		return nil
	}
	s := p.takeNextLocked(path, 0)
	if s == nil {
		if s, err = p.startLocked(device, path, 0, false, 0); err != nil {
			return err // the old song carries on
		}
	}
	p.handed = false
	closeSession(p.leaving)
	p.leaving, p.session = old, s
	go p.ramp(s, over)
	return nil
}

// ramp moves the sound from the leaving song to s.
func (p *Player) ramp(s *session, over time.Duration) {
	const step = 40 * time.Millisecond
	ticker := time.NewTicker(step)
	defer ticker.Stop()
	var done time.Duration
	for range ticker.C {
		p.mu.Lock()
		if p.session != s || p.leaving == nil {
			p.mu.Unlock()
			return
		}
		if !s.paused {
			done += step
		}
		// Equal power, so that the middle of the fade is not quieter.
		k := min(1, float64(done)/float64(over))
		s.gain, p.leaving.gain = math.Sin(k*math.Pi/2), math.Cos(k*math.Pi/2)
		p.applyVolumeLocked()
		if k >= 1 {
			closeSession(p.leaving)
			p.leaving = nil
		}
		p.mu.Unlock()
	}
}

// ready checks that path can be played and opens the sound device.
func (p *Player) ready(path string) (*oto.Context, error) {
	if p.ffmpeg == "" {
		return nil, errors.New("ffmpeg was not found, so nothing can be played")
	}
	if !remote(path) {
		if _, err := os.Stat(path); err != nil {
			return nil, errors.New("the file is missing")
		}
	}
	return output()
}

func (p *Player) startLocked(device *oto.Context, path string, at time.Duration, paused bool, gain float64) (*session, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := proc.Command(ctx, p.ffmpeg, DecodeArgs(path, at, p.sound.Filters())...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	errs := &bounded{}
	cmd.Stderr = errs
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("could not start ffmpeg: %w", err)
	}
	early := ahead(pipe)
	s := &session{path: path, filters: p.sound.Filters(), cancel: cancel, cmd: cmd, ahead: early, out: &counter{r: early, fx: newShaper(&p.tone)}, offset: at, paused: paused,
		rate: p.sound.Rate(), gain: gain, errs: errs, waited: make(chan struct{})}
	s.audio = device.NewPlayer(s.out)
	s.audio.SetBufferSize(bytesPerSec / 4)
	s.audio.SetVolume(p.volume * gain)
	if !paused {
		s.audio.Play()
	}
	return s, nil
}

func closeSession(s *session) {
	if s == nil {
		return
	}
	s.audio.Pause()
	s.cancel()
	_ = s.audio.Close()
	s.ahead.Close()
	go func() {
		_ = s.cmd.Wait() // reap the process
		close(s.waited)
	}()
}

func (p *Player) stopLocked() {
	closeSession(p.leaving)
	closeSession(p.session)
	closeSession(p.next)
	p.leaving, p.session, p.next, p.handed = nil, nil, nil, false
}

// Stop ends playback and its ffmpeg processes.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

// SetPaused pauses or resumes what is loaded.
func (p *Player) SetPaused(paused bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range []*session{p.session, p.leaving} {
		if s == nil {
			continue
		}
		s.paused = paused
		if paused {
			s.audio.Pause()
		} else {
			s.audio.Play()
		}
	}
}

func (p *Player) applyVolumeLocked() {
	for _, s := range []*session{p.session, p.leaving} {
		if s != nil {
			s.audio.SetVolume(p.volume * s.gain)
		}
	}
}

// loudness is the strength of signal for a volume from 0 to 1. Hearing is not
// even: given the volume itself, nearly all the change one hears would be
// crowded into the bottom of a slider. Its cube spreads it along the whole.
func loudness(v float64) float64 {
	v = max(0, min(1, v))
	return v * v * v
}

// SetVolume sets the volume from 0 to 1, as it is heard.
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = loudness(v)
	p.applyVolumeLocked()
}

// Loaded reports whether a file is loaded.
func (p *Player) Loaded() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session != nil
}

// Playing reports whether sound is coming out.
func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session != nil && !p.session.paused
}

// Position is the time the listener is hearing.
func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.session
	if s == nil {
		return 0
	}
	heard := max(0, s.out.n.Load()-int64(s.audio.BufferedSize()))
	// At double speed, each second heard is two of the song.
	return s.offset + time.Duration(float64(heard)*s.rate/bytesPerSec*float64(time.Second))
}

// Level is how loud what is heard now is, from 0 to 1.
func (p *Player) Level() float32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.session
	if s == nil || s.paused {
		return 0
	}
	// What was read but not yet played is still in the device's buffer.
	return s.out.level(s.out.n.Load() - int64(s.audio.BufferedSize()))
}

// ErrCut says a file failed after some of it had played.
var ErrCut = errors.New("the audio stopped early")

// Ended reports that the file played to its end, and any error ffmpeg gave.
func (p *Player) Ended() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.session
	// The next song has taken over: the one before it ended well.
	if p.handed {
		return true, nil
	}
	if s == nil || s.paused || !s.out.ended.Load() || s.audio.IsPlaying() {
		return false, nil
	}
	if msg := s.errs.String(); msg != "" {
		first := strings.SplitN(msg, "\n", 2)[0]
		if s.out.n.Load() == 0 {
			return true, errors.New(first)
		}
		return true, fmt.Errorf("%w: %s", ErrCut, first)
	}
	return true, nil
}
