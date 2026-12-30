package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The playing song's name, when it is too long for its place, rests for a
// second, slides all the way round at a reading pace, and rests again, as
// Apple Music shows it. Its ends fade instead of being cut. It is painted by
// itself: sliding does not build the screen again.

const (
	slideRest = time.Second
	// slideSpeed is in points a second, and slideGap the room between the
	// end of the name and its next beginning.
	slideSpeed = 32.0
	slideGap   = 56
	slideFade  = 18
	// The fade at an end is drawn in this many steps.
	fadeSteps = 5
)

type slideState struct {
	name   string
	size   float32
	weight int
	since  time.Time
	shaped *ui.TextLayout
	w, h   float32
	// slid says the name was too long the last time it was painted.
	slid bool
}

// slideAt is how far a name has slid after running for so long, where loop is
// its width and the gap, and how much of a rest is left.
func slideAt(run time.Duration, loop float32) (offset float32, resting time.Duration) {
	period := slideRest + time.Duration(float64(loop)/slideSpeed*float64(time.Second))
	at := run % period
	if at < slideRest {
		return 0, slideRest - at
	}
	return min(loop, float32((at-slideRest).Seconds()*slideSpeed)), 0
}

// sliding is a one-line name that slides when it does not fit. With motion
// turned down it is cut off with an ellipsis instead.
func (a *App) sliding(c *ui.Context, key, name string, size float32, weight int, color ui.Color, centred bool) ui.Element {
	box := ui.Row(c.Key(key)).AlignSelf(ui.Stretch).MinWidth(0).Shrink(0)
	if a.still(c) {
		if centred {
			box.Justify(ui.Center)
		}
		box.Children(func() { line(c, name, size, weight, color).MinWidth(0) })
		return box
	}
	if a.slides == nil {
		a.slides = map[string]*slideState{}
	}
	state := a.slides[key]
	if state == nil || state.name != name || state.size != size || state.weight != weight {
		shaped := ui.ShapeRichText([]ui.Span{{Text: name, Font: fontUI, Size: size, Weight: weight}}, ui.Font{Family: fontUI, Size: size, Weight: weight}, 0)
		w, h := shaped.Size()
		state = &slideState{name: name, size: size, weight: weight, since: time.Now(), shaped: shaped, w: w, h: h}
		a.slides[key] = state
	}
	box.Label(name).Clip()
	// The name's own room, which the column it is in is sized by.
	box.Children(func() { ui.Box(c).Size(state.w, state.h).Shrink(0) })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if state.w <= r.W+0.5 {
			state.slid, state.since = false, time.Now()
			x := r.X
			if centred {
				x += (r.W - state.w) / 2
			}
			p.TextLayout(state.shaped, x, r.Y, color)
			return
		}
		state.slid = true
		offset, resting := slideAt(time.Since(state.since), state.w+slideGap)
		if resting > 0 {
			p.After(resting)
		} else {
			p.AnimationFrameRate(30)
		}
		// One strip of the name, as much of it as shows there, at an ink.
		strip := func(from, width float32, ink ui.Color) {
			if width <= 0 {
				return
			}
			p.Clip(ui.Rect{X: from, Y: r.Y, W: width, H: r.H}, 0, func() {
				p.TextLayout(state.shaped, r.X-offset, r.Y, ink)
				p.TextLayout(state.shaped, r.X-offset+state.w+slideGap, r.Y, ink)
			})
		}
		right := min(slideFade, r.W/4)
		left := right
		if resting > 0 {
			left = 0 // at rest the first letters are read in full
		}
		strip(r.X+left, r.W-left-right, color)
		for i := range fadeSteps {
			ink := color.Alpha(float32(color.A) / 255 * (float32(i) + 0.5) / fadeSteps)
			strip(r.X+left*float32(i)/fadeSteps, left/fadeSteps, ink)
			strip(r.X+r.W-right*float32(i+1)/fadeSteps, right/fadeSteps, ink)
		}
	})
	return box
}
