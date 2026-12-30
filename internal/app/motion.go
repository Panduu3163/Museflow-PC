package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The Android app's motion (NavMotion): what arrives slows down and takes
// longer than what leaves, which speeds away.
var (
	arrive = ui.CubicBezier(0.05, 0.7, 0.1, 1)
	leave  = ui.CubicBezier(0.3, 0, 0.8, 0.15)
)

const (
	// A PC screen wants quicker moves than a phone: Windows' own controls take
	// 80 to 250 ms.
	arriveTime = 260 * time.Millisecond
	leaveTime  = 90 * time.Millisecond
)

// still says whether to keep things from moving: asked for here or of the
// desktop.
func (a *App) still(c *ui.Context) bool {
	return a.lib.Settings().Look.Still || c.Preferences().ReduceMotion
}

// place names what the sheet shows and how deep it is.
func (a *App) place() (key string, depth int) {
	key = "page-" + itoa(int(a.page))
	if a.page > pageSettings {
		depth = 1 + len(a.pages)
		key += "-" + itoa(len(a.pages))
	}
	if a.page == pageLibrary && a.filter != nil {
		depth, key = 1, key+"-"+a.filter.name
	}
	return key, depth
}

// stage shows a page, moving from the last one as the two are related: tabs
// fade through, going deeper slides across and back slides the other way.
func (a *App) stage(c *ui.Context, build func()) {
	key, depth := a.place()
	if key != a.fx.place {
		a.fx.step = 0
		if a.fx.place != "" && depth != a.fx.depth {
			a.fx.step = 1
			if depth < a.fx.depth {
				a.fx.step = -1
			}
		}
		a.fx.place, a.fx.depth = key, depth
	}
	width, _ := c.Size()
	shift := width / 10
	enter := ui.Motion{Scale: 0.965}
	out := ui.Motion{}
	switch a.fx.step {
	case 1:
		enter, out = ui.Motion{X: shift}, ui.Motion{X: -shift / 2}
	case -1:
		enter, out = ui.Motion{X: -shift / 2}, ui.Motion{X: shift, Scale: 0.95}
	}
	t := ui.ElementTransition{Duration: arriveTime, Ease: arrive, ExitDuration: leaveTime, ExitEase: leave,
		Enter: &enter, Exit: &out, AfterExits: true}
	// A cover flying to the new page needs that page at once.
	if a.fx.fly != "" && a.fx.step == 1 {
		t.AfterExits = false
	}
	if a.still(c) {
		t.Duration, t.ExitDuration = -1, -1
	}
	ui.Box(c.Key("stage")).Grow(1).MinHeight(0).ChildExit(out).Children(func() {
		page := ui.Column(c.Key(key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Transition(t)
		page.Children(build)
	})
}

// easeIn holds what has just taken another's place on a page, as one tab does
// another's: it fades in and settles. What it replaces goes at once, so the two
// never share a list's place in itself.
func (a *App) easeIn(c *ui.Context, key string) ui.Element {
	t := ui.ElementTransition{Duration: 240 * time.Millisecond, Ease: arrive, ExitDuration: -1, Enter: &ui.Motion{Y: 12}}
	if a.still(c) {
		t.Duration = -1
	}
	return ui.Column(c.Key(key)).AlignItems(ui.Stretch).Transition(t)
}

// pressed shrinks an element a little while it is held down.
func pressed(el ui.Element, to float32) ui.Element {
	want := float32(1)
	if el.Pressed() {
		want = to
	}
	k := el.AnimateTo("held", want, ui.Snappy)
	return el.Scale(k, k)
}

// glyph draws an icon that springs over to the next when it changes, as the
// heart or play and pause do.
func glyph(c *ui.Context, icon *ui.SVG, size float32, color ui.Color) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		ui.Column(c.Key(icon)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Transition(ui.ElementTransition{Animation: &ui.Bouncy, ExitDuration: 120 * time.Millisecond,
				Enter: &ui.Motion{Scale: 0.4}, Exit: &ui.Motion{Scale: 0.4}}).
			Children(func() { ui.Icon(c, icon).FontSize(size).TextColor(color) })
	})
}

// flight names the cover that flies from a card to the page it opens, as
// shared elements do on the phone.
type flight struct{ key string }

// lands makes el the far end of the flight under way.
func (a *App) lands(c *ui.Context, el ui.Element) {
	if a.fx.fly != "" && !a.still(c) {
		el.Transition(ui.ElementTransition{Animation: &ui.Snappy, Match: flight{a.fx.fly}, Fly: true, ScaleContent: true})
	}
}

// heartBurst is the ring and sparks around a heart that was just pressed to
// like a song.
func (a *App) heartBurst(c *ui.Context, button ui.Element, id int, ink ui.Color) {
	const span = 520 * time.Millisecond
	at, ok := a.fx.liked[id]
	if !ok || time.Since(at) > span || a.still(c) {
		return
	}
	button.DrawOver(func(p *ui.Painter, r ui.Rect) {
		age := float32(time.Since(at)) / float32(span)
		if age >= 1 {
			return
		}
		p.AnimationFrame()
		out := 1 - (1-age)*(1-age)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		ring := r.W * (0.25 + 0.45*out)
		p.Stroke(ui.Rect{X: cx - ring, Y: cy - ring, W: 2 * ring, H: 2 * ring}, ink.Alpha(0.7*(1-age)), ring, 2.5*(1-age)+0.5)
		for i := range 7 {
			angle := float64(i) / 7 * 2 * math.Pi
			d := r.W * (0.35 + 0.5*out)
			dot := 2.6 * (1 - age)
			x, y := cx+d*float32(math.Cos(angle)), cy+d*float32(math.Sin(angle))
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, ink.Alpha(1-age), dot)
		}
	})
}

// spinning turns a button once for each press, as shuffle and repeat do.
func (a *App) spinning(c *ui.Context, button ui.Element, key string) {
	if !a.still(c) {
		button.Rotate(button.AnimateTo("spin", float32(a.fx.spins[key])*360, ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseOut}))
	}
}

func (a *App) spin(key string) {
	if a.fx.spins == nil {
		a.fx.spins = map[string]int{}
	}
	a.fx.spins[key]++
}

// nudge moves a skip button the way it skips while it is held, and lets it
// spring back.
func (a *App) nudge(c *ui.Context, button ui.Element, way float32) {
	if a.still(c) {
		return
	}
	held := boolTo(button.Pressed())
	button.Translate(way*4*button.AnimateTo("nudge", held, ui.Bouncy), 0)
}
