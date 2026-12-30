package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// A long page builds everything it holds each time it is drawn, though most of
// it is far out of sight. What is far off only holds its room.

// nearMargin is how far beyond the window things are still built, so that
// scrolling never reaches them before they are there.
const nearMargin = 700

// near builds what it is given only while it is close to the window.
func (a *App) near(c *ui.Context, key any, build func()) {
	box := ui.Column(c.Key(key)).Shrink(0)
	at := box.LayoutBounds()
	width, height := c.Size()
	if at.W > 0 && at.H > 0 &&
		(at.Y > height+nearMargin || at.Y+at.H < -nearMargin || at.X > width+nearMargin || at.X+at.W < -nearMargin) {
		box.Size(at.W, at.H)
		// Painted only if it has come into sight without the page being built
		// again: ask for that.
		box.Draw(func(p *ui.Painter, _ ui.Rect) { c.Invalidate() })
		return
	}
	box.Children(build)
}

// shuffled once for the day is kept, rather than done each time the page is
// drawn.
type dayOrder struct {
	generation, day int
	ids             []int
}

// todays is daily, remembered until the library or the day changes.
func (a *App) todays(key string, ids []int, salt int) []int {
	if kept, ok := a.orders[key]; ok && kept.generation == a.generation && kept.day == a.home_.day && len(kept.ids) == len(ids) {
		return kept.ids
	}
	if a.orders == nil {
		a.orders = map[string]dayOrder{}
	}
	out := daily(slices.Clone(ids), a.home_.day, salt)
	a.orders[key] = dayOrder{a.generation, a.home_.day, out}
	return out
}
