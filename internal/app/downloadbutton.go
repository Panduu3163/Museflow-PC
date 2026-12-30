package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

// The Android app's download button (DownloadGlyph): an arrow over its tray;
// while the song comes down the tray becomes a ring that fills, with the arrow
// falling inside it; then the arrow bends into a tick. One button does all of
// it: download, cancel, and remove.

type downloadState int

const (
	notDownloaded downloadState = iota
	downloadingNow
	isDownloaded
)

// downloadStateOf says where a song's download is, and how far along.
func (a *App) downloadStateOf(t library.Track) (downloadState, float32) {
	if done, busy := a.downloading[t.Video]; busy {
		return downloadingNow, float32(done)
	}
	if t.File != "" {
		return isDownloaded, 1
	}
	return notDownloaded, 0
}

func (s downloadState) label() string {
	switch s {
	case downloadingNow:
		return "Cancel download"
	case isDownloaded:
		return "Remove download"
	}
	return "Download"
}

// downloadButton is the button for an online song.
func (a *App) downloadButton(c *ui.Context, s theme.Scheme, key string, t library.Track, size float32) {
	phase, done := a.downloadStateOf(t)
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(theme.RadiusFull).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(phase.label())
	tip := phase.label()
	switch phase {
	case downloadingNow:
		tip = itoa(int(done*100)) + "% · click to cancel"
	case isDownloaded:
		tip = "Downloaded · click to remove"
	}
	b.Tooltip(tip)
	ink := s.OnSurface.Alpha(0.8)
	if phase == isDownloaded {
		ink = s.Primary
	}
	// No circle of its own: it sits in the pill, like the buttons beside it.
	b.Background(state(b, ui.Transparent, ink))
	pressed(b, 0.88)
	b.Children(func() { a.downloadGlyph(c, phase, done, size*0.55, ink) })
	if !b.Clicked() {
		return
	}
	switch phase {
	case notDownloaded:
		a.download(t.ID)
	case downloadingNow:
		a.cancelDownload(t.Video)
	case isDownloaded:
		a.removeDownload(t.ID)
	}
}

// downloadGlyph is the button's picture, on the phone's 256 grid.
func (a *App) downloadGlyph(c *ui.Context, state downloadState, done, size float32, ink ui.Color) {
	still := a.still(c)
	box := ui.Box(c).Size(size, size).Shrink(0)
	ease := func(key string, target float32, d time.Duration) float32 {
		if still {
			return target
		}
		return box.AnimateTo(key, target, ui.Animation{Duration: d, Ease: ui.EaseInOut})
	}
	busy := state == downloadingNow
	ring := ease("ring", boolTo(busy), 260*time.Millisecond)
	filled := ease("filled", done, 300*time.Millisecond)
	tick := ease("tick", boolTo(state == isDownloaded), 420*time.Millisecond)
	// The tick pops as it settles.
	pop := float32(1)
	if tick > 0.75 && tick < 1 {
		pop = 1 + 0.2*float32(math.Sin(float64((tick-0.75)/0.25)*math.Pi))
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		unit := r.W / 256
		at := func(x, y float32) (float32, float32) {
			return r.X + r.W/2 + (x-128)*unit*pop, r.Y + r.H/2 + (y-128)*unit*pop
		}
		width := max(1.5, 18*unit)
		stroke := func(color ui.Color, points ...[2]float32) {
			var path ui.Path
			for i, point := range points {
				x, y := at(point[0], point[1])
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			p.StrokePath(&path, width, color)
		}
		mix := func(from, to, t float32) float32 { return from + (to-from)*t }
		fall, turn := float32(0.5), 0.0
		if busy && !still {
			p.AnimationFrameRate(30)
			now := time.Now().UnixMilli()
			fall = float32(now%850) / 850
			turn = float64(now%1100) / 1100 * 2 * math.Pi
		}
		// The tray: its sides fold away as the tick forms.
		if ring < 1 {
			tray := ink.Alpha(float32(ink.A) / 255 * (1 - ring))
			side := mix(144, 208, tick)
			stroke(tray, [2]float32{40, side}, [2]float32{40, 208}, [2]float32{216, 208}, [2]float32{216, side})
		}
		// The ring, around everything while the file comes down.
		if ring > 0 {
			arc := func(color ui.Color, from, sweep float64) {
				const radius = 108
				steps := max(2, int(sweep/0.12))
				points := make([][2]float32, steps+1)
				for i := range points {
					angle := from + sweep*float64(i)/float64(steps)
					points[i] = [2]float32{128 + radius*float32(math.Cos(angle)), 128 + radius*float32(math.Sin(angle))}
				}
				stroke(color, points...)
			}
			arc(ink.Alpha(0.22*ring), 0, 2*math.Pi)
			if filled > 0.02 {
				arc(ink.Alpha(ring), -math.Pi/2, 2*math.Pi*float64(filled))
			} else {
				arc(ink.Alpha(ring), turn-math.Pi/2, 1.4)
			}
		}
		// The arrow, smaller and falling while busy, then bent into a tick.
		shrink := mix(1, 0.52, ring)
		drop, fade := float32(0), float32(1)
		if busy && !still {
			drop = mix(-46, 46, fall) * ring
			fade = max(0, min(1, 1-float32(math.Abs(float64(fall-0.5)))*1.6))
		}
		arrow := ink.Alpha(float32(ink.A) / 255 * mix(1, fade, ring))
		point := func(x, y float32) [2]float32 { return [2]float32{128 + (x-128)*shrink, 128 + (y-128)*shrink + drop} }
		tipX, tipY := mix(128, 104, tick), mix(144, 152, tick)
		stroke(arrow, point(mix(128, 104, tick), mix(32, 152, tick)), point(tipX, tipY))
		stroke(arrow, point(mix(80, 56, tick), mix(96, 104, tick)), point(tipX, tipY), point(mix(176, 208, tick), mix(96, 48, tick)))
	})
}
