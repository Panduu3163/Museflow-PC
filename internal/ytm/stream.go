package ytm

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"museflow/internal/proc"
)

// Stream is where a song's audio is. The address stops working after a few
// hours.
type Stream struct {
	URL       string
	UserAgent string
	Seconds   float64
	Expires   time.Time

	// How the address was found, for the playback details.
	Source  string // "Direct" or "yt-dlp"
	Client  string // the YouTube player asked as
	Format  string // the audio's kind, such as audio/webm
	Bitrate int    // in bits a second, when YouTube says
	Tries   int
	Took    time.Duration
}

// audioHost refuses to hand ffmpeg anything but YouTube's media servers.
func audioHost(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.User == nil && strings.HasSuffix(u.Hostname(), ".googlevideo.com")
}

// lasting is the length the audio server's address gives, or 0.
func lasting(address string) float64 {
	u, err := url.Parse(address)
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(u.Query().Get("dur"), 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return seconds
}

func expiry(address string) time.Time {
	soon := time.Now().Add(time.Hour)
	u, err := url.Parse(address)
	if err != nil {
		return soon
	}
	n, err := strconv.ParseInt(u.Query().Get("expire"), 10, 64)
	if err != nil {
		return soon
	}
	// A margin, so that an address does not die in the middle of a seek.
	return time.Unix(n, 0).Add(-10 * time.Minute)
}

// Stream finds the audio of a song: first by asking as the visionOS player,
// which answers in a moment, then with yt-dlp when there is one.
func (c *Client) Stream(ctx context.Context, videoID string) (Stream, error) {
	if !ValidID(videoID) {
		return Stream{}, errors.New("that song has no address")
	}
	began := time.Now()
	s, direct := c.direct(ctx, videoID)
	if direct == nil {
		s.Took = time.Since(began)
		return s, nil
	}
	if ctx.Err() != nil || errors.Is(direct, ErrOffline) || c.Ytdlp == "" {
		return Stream{}, direct
	}
	log.Printf("stream %s: the direct request failed (%v); trying yt-dlp", videoID, direct)
	s, err := c.resolve(ctx, videoID)
	s.Took = time.Since(began)
	return s, err
}

// visitors is how many visitor numbers are tried for one song.
const visitors = 8

// errLimited says the audio server would not send the whole song.
var errLimited = errors.New("the audio server answered HTTP 403")

// direct asks YouTube for the song's address. YouTube gives some visitor
// numbers only the first megabyte of any song: with one of those every song
// would be refused until the app was restarted, so another is taken instead.
// A request YouTube refuses outright, to have someone sign in for instance, is
// not repeated.
func (c *Client) direct(ctx context.Context, videoID string) (Stream, error) {
	for tried := 1; ; tried++ {
		s, err := c.ask(ctx, videoID)
		s.Tries = tried
		if !errors.Is(err, errLimited) || tried == visitors || ctx.Err() != nil {
			return s, err
		}
		log.Printf("stream %s: YouTube limits this visitor; asking as a new one", videoID)
		c.newVisitor()
	}
}

func (c *Client) ask(ctx context.Context, videoID string) (Stream, error) {
	if c.visitorData() == "" {
		if _, err := c.post(ctx, stranger, "visitor_id", nil, nil); err != nil {
			return Stream{}, err
		}
	}
	root, err := c.post(ctx, visionOS, "player", nil, map[string]any{"videoId": videoID, "contentCheckOk": true, "racyCheckOk": true})
	if err != nil {
		return Stream{}, err
	}
	if status := str(root, "playabilityStatus", "status"); status != "OK" {
		reason := clean(str(root, "playabilityStatus", "reason"))
		if reason == "" {
			reason = "it is not available"
		}
		return Stream{}, fmt.Errorf("YouTube will not play this song: %s", reason)
	}
	// The best audio under the cap, or the smallest there is when none is.
	ceiling := float64(c.quality.Load()) * 1000
	var best, smallest Stream
	var size, smallestSize int64
	for _, f := range list(root, "streamingData", "adaptiveFormats") {
		address := str(f, "url")
		rate, _ := at(f, "averageBitrate").(float64)
		if rate <= 0 {
			rate, _ = at(f, "bitrate").(float64)
		}
		drc, _ := at(f, "isDrc").(bool)
		// Dubbed tracks and volume-squashed copies are passed over.
		other := at(f, "audioTrack") != nil && at(f, "audioTrack", "audioIsDefault") != true
		kind := str(f, "mimeType")
		if !strings.HasPrefix(kind, "audio/") || drc || other || !audioHost(address) {
			continue
		}
		ms, _ := strconv.ParseFloat(str(f, "approxDurationMs"), 64)
		bytes, _ := strconv.ParseInt(str(f, "contentLength"), 10, 64)
		kind, _, _ = strings.Cut(kind, ";")
		found := Stream{URL: address, UserAgent: browserAgent, Seconds: ms / 1000, Source: "Direct", Client: "visionOS", Format: kind, Bitrate: int(rate)}
		if smallest.URL == "" || found.Bitrate < smallest.Bitrate {
			smallest, smallestSize = found, bytes
		}
		if (ceiling <= 0 || rate <= ceiling) && (best.URL == "" || found.Bitrate > best.Bitrate) {
			best, size = found, bytes
		}
	}
	if best.URL == "" {
		best, size = smallest, smallestSize
	}
	if best.URL == "" {
		return Stream{}, errors.New("YouTube offered no audio for this song")
	}
	best.Expires = expiry(best.URL)
	if best.Seconds <= 0 {
		best.Seconds = lasting(best.URL)
	}
	if err := c.whole(ctx, best, size); err != nil {
		return Stream{}, err
	}
	return best, nil
}

// whole finds out whether all of the song will be sent, by asking about its
// last byte, as the Android app does: the first byte, and the first megabyte,
// are granted even to a visitor who will be refused the rest. Nothing is
// downloaded.
func (c *Client) whole(ctx context.Context, s Stream, size int64) error {
	method, wanted := http.MethodHead, "bytes="+strconv.FormatInt(size-1, 10)+"-"+strconv.FormatInt(size-1, 10)
	if size <= 0 {
		// Of unknown size: ask for all of it, as ffmpeg will, and read only
		// the answer's status.
		method, wanted = http.MethodGet, "bytes=0-"
	}
	req, err := http.NewRequestWithContext(ctx, method, s.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", wanted)
	req.Header.Set("User-Agent", s.UserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrOffline
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusMethodNotAllowed:
		return nil
	case http.StatusForbidden:
		return errLimited
	}
	return fmt.Errorf("the audio server answered HTTP %d", resp.StatusCode)
}

// SetQuality caps the bit rate of the audio asked for, in thousands of bits a
// second; zero asks for the best.
func (c *Client) SetQuality(kbps int) { c.quality.Store(int32(kbps)) }

// resolve asks yt-dlp, as Echo Music Desktop does: as the visionOS player,
// which needs no JavaScript, and then as yt-dlp chooses for itself with a
// JavaScript runtime. Unlike there, an address is taken only if the whole song
// will be sent, and the visionOS player is asked three times: each run of
// yt-dlp is a new visitor to YouTube, and left to choose it may take a player
// whose audio is refused (the TV one, in version 2026.12.12).
func (c *Client) resolve(ctx context.Context, videoID string) (Stream, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var err error
	for _, plain := range []bool{true, true, true, false} {
		var s Stream
		if s, err = c.ytdlp(ctx, videoID, plain); err == nil {
			return s, nil
		}
		log.Printf("stream %s: yt-dlp: %v", videoID, err)
		// Asked to show that it is not a program, it stops.
		if ctx.Err() != nil || strings.Contains(err.Error(), "not a bot") {
			break
		}
	}
	return Stream{}, err
}

// ytdlp runs yt-dlp once. It keeps no cache of its own.
func (c *Client) ytdlp(ctx context.Context, videoID string, plain bool) (Stream, error) {
	// Segmented formats are no use to ffmpeg here.
	choose := "youtube:skip=hls,dash"
	if plain {
		choose += ";player_client=visionos"
	}
	format := "bestaudio"
	if kbps := c.quality.Load(); kbps > 0 {
		format = "bestaudio[abr<=" + strconv.FormatInt(int64(kbps), 10) + "]/worstaudio"
	}
	args := []string{"--ignore-config", "--no-plugin-dirs", "--no-cache-dir", "--no-playlist", "--no-warnings",
		"-f", format, "-g", "--extractor-args", choose}
	if !plain && c.Runtime != "" {
		args = append(args, "--no-js-runtimes", "--js-runtimes", c.Runtime)
	}
	args = append(args, "--", "https://www.youtube.com/watch?v="+videoID)
	out, err := c.run(ctx, args...)
	if err != nil {
		if why := complaint(err); why != "" {
			return Stream{}, errors.New("yt-dlp could not get this song: " + why)
		}
		return Stream{}, fmt.Errorf("yt-dlp could not get this song: %w", err)
	}
	address := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if !audioHost(address) {
		return Stream{}, errors.New("yt-dlp returned an unexpected address")
	}
	s := Stream{URL: address, UserAgent: browserAgent, Expires: expiry(address), Seconds: lasting(address), Source: "yt-dlp"}
	var size int64
	if u, err := url.Parse(address); err == nil {
		query := u.Query()
		size, _ = strconv.ParseInt(query.Get("clen"), 10, 64)
		s.Client, s.Format = query.Get("c"), query.Get("mime")
	}
	return s, c.whole(ctx, s, size)
}

// complaint is the last error yt-dlp printed, so that the log says why.
func complaint(err error) (why string) {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return ""
	}
	for line := range strings.SplitSeq(string(exit.Stderr), "\n") {
		if said, ok := strings.CutPrefix(strings.TrimSpace(line), "ERROR:"); ok {
			why = strings.TrimSpace(said)
		}
	}
	return why
}

// runYtdlp runs the program and returns what it printed. A JavaScript runtime
// it starts is told to keep its cache beside itself, not in the user's folder.
func (c *Client) runYtdlp(ctx context.Context, args ...string) ([]byte, error) {
	cmd := proc.Command(ctx, c.Ytdlp, args...)
	if name, path, ok := strings.Cut(c.Runtime, ":"); ok && name == "deno" && os.Getenv("DENO_DIR") == "" {
		cmd.Env = append(os.Environ(), "DENO_DIR="+filepath.Join(filepath.Dir(path), "cache"))
	}
	return cmd.Output()
}
