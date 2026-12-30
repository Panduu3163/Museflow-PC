package app

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// The whole app can be drawn larger or smaller, as a browser's page can.

// zooms are the sizes offered, in percent.
var zooms = []int{80, 90, 100, 110, 125}

// narrowest is the least width, in the app's own measure, that its layout fits.
const narrowest = 900

// drawZoom applies the size chosen, or as much of it as the window has room
// for.
func (a *App) drawZoom(c *ui.Context) {
	z := float32(a.zoomPercent()) / 100
	if z > 1 {
		width, _ := c.Size()
		room := width * c.Zoom() / narrowest
		// In hundredths, so that it settles rather than creeping frame by frame.
		room = float32(math.Floor(float64(room)*100+0.001)) / 100
		z = min(z, max(1, room))
	}
	c.SetZoom(z)
}

// zoomPercent is the size chosen.
func (a *App) zoomPercent() int {
	z := a.lib.Settings().Look.Zoom
	if !slices.Contains(zooms, z) {
		return 100
	}
	return z
}

func (a *App) setZoom(percent int) {
	st := a.lib.Settings()
	st.Look.Zoom = percent
	if percent == 100 {
		st.Look.Zoom = 0
	}
	a.lib.SetSettings(st)
	a.save()
}

// zoomBy goes so many sizes up or down.
func (a *App) zoomBy(steps int) {
	i := slices.Index(zooms, a.zoomPercent())
	next := zooms[max(0, min(len(zooms)-1, i+steps))]
	if next == a.zoomPercent() {
		return
	}
	a.setZoom(next)
	a.say("Size " + itoa(next) + "%")
}

func (a *App) zoomShortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyEqual) {
		a.zoomBy(1)
	}
	if c.Shortcut(ui.Cmd, ui.KeyMinus) {
		a.zoomBy(-1)
	}
	if c.Shortcut(ui.Cmd, ui.Key0) {
		a.setZoom(100)
		a.say("Size 100%")
	}
}
