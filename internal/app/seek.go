package app

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"log"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/proc"
	"museflow/internal/theme"
)

// The Android app's seek bars: slim (its default), thick, wavy, squiggly, and
// the song's waveform, still or bouncing at the playhead.

var seekStyles = []struct{ key, label string }{
	{"", "Slim"}, {"thick", "Default"}, {"wavy", "Wavy"}, {"squiggly", "Squiggly"}, {"bars", "Wave bars"}, {"pulse", "Pulse bars"},
}

// seekSlider is a slider drawn in a style. It returns the value shown and
// whether the user let go of a new one.
func (a *App) seekSlider(c *ui.Context, s theme.Scheme, style, key string, t library.Track, draft *float64, value float64, active *bool, ink ui.Color) (float64, bool) {
	high := max(1, t.Seconds)
	known := t.Seconds > 0
	if !known {
		value = 0
	}
	if !*active || !known {
		*draft = value
	}
	height := float32(20)
	if style == "bars" || style == "pulse" {
		height = 34
	}
	el := ui.SliderBase(c.Key(key), draft, 0, high).Height(height).PaddingX(7).Label("Seek")
	released := false
	if el.Changed() {
		*active = true
	}
	if *active && !el.Pressed() {
		*active, released = false, true
	}
	hot := el.Hovered() || el.Pressed() || el.FocusVisible()
	shown := float32(max(0, min(1, *draft/high)))
	playing := a.player.Playing() && !a.still(c) && !*active
	var peaks []float32
	if style == "bars" || style == "pulse" {
		peaks = a.peaks(t)
	}
	track := s.OnSurface.Alpha(0.18)
	// While the song plays the bar reads the position as it is painted, so it
	// glides rather than stepping with the window's updates.
	live := known && playing && a.current == t.ID && a.loading == 0
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		bar := ui.Rect{X: r.X + 7, Y: r.Y, W: r.W - 14, H: r.H}
		at := shown
		if live {
			p.AnimationFrameRate(30)
			at = float32(max(0, min(1, a.position()/high)))
		}
		drawSeek(p, bar, style, at, hot, playing, peaks, ink, track, s.OnSurface)
	})
	return *draft, released && known
}

func drawSeek(p *ui.Painter, r ui.Rect, style string, shown float32, hot, playing bool, peaks []float32, ink, track, knob ui.Color) {
	centre := r.Y + r.H/2
	at := r.X + r.W*shown
	dot := func(radius float32, c ui.Color) {
		p.Fill(ui.Rect{X: at - radius, Y: centre - radius, W: 2 * radius, H: 2 * radius}, c, radius)
	}
	now := float64(time.Now().UnixMilli()%1_000_000) / 1000
	switch style {
	case "wavy", "squiggly":
		length, high, period := max(90, float64(r.W)/3), 4.0, 3.2
		if style == "squiggly" {
			length, high, period = 26, 3, 1.2
		}
		if !playing {
			high, now = 0, 0
		} else {
			p.AnimationFrameRate(30)
		}
		const gap = 10
		if end := at - gap; end > r.X {
			var path ui.Path
			path.MoveTo(r.X, centre)
			step := float32(max(2, length/24))
			// The wave settles flat as it reaches the knob.
			for x := r.X; ; x = min(end, x+step) {
				taper := min(1, float64(end-x)/(length*0.45))
				if style == "squiggly" {
					taper = min(1, float64(end-x)/14)
				}
				y := centre + float32(math.Sin(float64(x-r.X)/length*2*math.Pi-now/period*2*math.Pi)*high*taper)
				path.LineTo(x, y)
				if x >= end {
					break
				}
			}
			p.StrokePath(&path, 4, ink)
		}
		if from := at + gap; from < r.X+r.W {
			p.Fill(ui.Rect{X: from, Y: centre - 2, W: r.X + r.W - from, H: 4}, track, 2)
		}
		dot(7, ink)

	case "bars", "pulse":
		const width, gap = 3, 2.4
		n := max(8, int((r.W+gap)/(width+gap)))
		space := (r.W - float32(n)*width) / float32(n-1)
		if style == "pulse" && playing {
			p.AnimationFrameRate(30)
		}
		phase := math.Mod(now, 0.9) / 0.9
		for k := range n {
			level := float32(0.3)
			if len(peaks) > 0 {
				level = peaks[k*len(peaks)/n]
			}
			h := max(3, level*r.H*0.86)
			x := r.X + float32(k)*(width+space)
			if d := math.Abs(float64(x-at)) / float64(r.W); style == "pulse" && playing && d < 0.1 {
				h = min(r.H*0.86, h*float32(1+0.9*(1-d/0.1)*(0.5+0.5*math.Sin(2*math.Pi*(phase+float64(k)*0.13)))))
			}
			c := track
			if x+width <= at {
				c = ink
			}
			p.Fill(ui.Rect{X: x, Y: centre - h/2, W: width, H: h}, c, width/2)
		}
		p.Fill(ui.Rect{X: at - 1, Y: r.Y + 2, W: 2, H: r.H - 4}, ink, 1)

	default:
		height := float32(4)
		if style == "thick" {
			height = 8
		}
		if hot {
			height += 2
		}
		bar := ui.Rect{X: r.X, Y: centre - height/2, W: r.W, H: height}
		p.Fill(bar, track, height/2)
		p.Fill(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W * shown, H: height}, ink, height/2)
		if hot {
			dot(7, knob)
		}
	}
}

const peakCount = 96

// sketch is a waveform made up from the song's name, shown until the real one
// is measured, and for songs that are only online.
func sketch(seed string) []float32 {
	out := make([]float32, peakCount)
	x := hashed(seed)*6 + 1
	for i := range out {
		n := float64(i)
		out[i] = float32(0.24 + 0.34*math.Abs(math.Sin(n*0.27*x)) + 0.3*math.Abs(math.Sin(n*0.83+x*4))*math.Abs(math.Sin(n*0.11)))
		out[i] = min(1, out[i])
	}
	return out
}

// peaks is the song's waveform, measured in the background for files.
func (a *App) peaks(t library.Track) []float32 {
	if found, ok := a.fx.peaks[t.ID]; ok {
		return found
	}
	if a.fx.peaks == nil || len(a.fx.peaks) > 64 {
		a.fx.peaks = map[int][]float32{}
	}
	made := sketch(t.Artist + t.Title)
	a.fx.peaks[t.ID] = made
	file := t.Path
	if t.Video != "" {
		file = t.File
	}
	if file == "" || a.ffmpeg == "" {
		return made
	}
	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		found, err := measure(ctx, a.ffmpeg, file, t.Seconds)
		if err != nil {
			log.Printf("measuring %s: %v", file, err)
			return
		}
		a.update(func() { a.fx.peaks[t.ID] = found })
	})
	return made
}

// measure decodes a file and keeps the loudest sample of each slice.
func measure(ctx context.Context, ffmpeg, file string, seconds float64) ([]float32, error) {
	const rate = 4000
	args := append([]string{"-v", "error", "-nostdin"}, proc.Allow(file)...)
	cmd := proc.Command(ctx, ffmpeg, append(args, "-i", file, "-vn", "-ac", "1", "-ar", "4000", "-f", "s16le", "-")...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	per := max(1, int(seconds*rate)/peakCount)
	out := make([]float32, peakCount)
	in := bufio.NewReader(pipe)
	var sample [2]byte
	top := float32(0)
	for i := 0; ; i++ {
		if _, err := io.ReadFull(in, sample[:]); err != nil {
			break
		}
		v := float32(math.Abs(float64(int16(binary.LittleEndian.Uint16(sample[:]))))) / 32768
		slot := min(peakCount-1, i/per)
		out[slot] = max(out[slot], v)
		top = max(top, v)
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	if top > 0 {
		for i := range out {
			out[i] = max(0.06, out[i]/top)
		}
	}
	return out, nil
}
