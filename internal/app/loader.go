package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/theme"
)

// Whatever is on its way is shown by the MuseFlow logo, in its own colours,
// filling from the bottom up again and again, as the Android app's mark does
// while it fetches lyrics.

// markShape is the logo's outline in one colour, for the part not yet filled.
var markShape = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="24 22 58 58" fill="currentColor"><path d="M 59.20 61.50 C 59.20 70.60, 52.35 76.70, 44.00 76.70 C 35.60 76.70, 28.80 69.90, 28.80 61.50 C 28.80 53.10, 35.60 46.30, 44.00 46.30 C 47.40 46.30, 49.70 44.40, 49.70 40.60 L 49.70 30.20 C 49.70 27.60, 52.10 26.20, 54.90 27.20 C 62.80 30.00, 69.60 32.40, 74.80 33.40 C 77.20 33.85, 78.20 35.80, 77.45 38.20 C 76.60 41.40, 75.20 45.60, 73.60 49.20 C 72.70 51.60, 70.60 52.30, 68.10 51.20 C 64.50 49.60, 61.60 48.20, 59.20 47.30 Z M 49.61 59.68 C 48.72 56.95, 45.49 55.55, 42.39 56.55 C 39.29 57.56, 37.50 60.59, 38.39 63.32 C 39.28 66.05, 42.51 67.45, 45.61 66.45 C 48.71 65.44, 50.50 62.41, 49.61 59.68 Z"/></svg>`))

const (
	fillTime = 1400 * time.Millisecond
	// The mark's top and bottom within its box, which leaves a margin.
	markTop    = (26.2 - 22) / 58
	markBottom = (76.7 - 22) / 58
	// A wait shorter than this shows nothing on the play button.
	loaderPatience = 250 * time.Millisecond
)

// filled is how far up the mark is coloured, so far into one filling: slow to
// start and to finish, as Material's standard easing is.
func filled(part float32) float32 {
	// The Bézier (0.4, 0, 0.2, 1), solved for the time by halving.
	curve := func(u, a, b float32) float32 { v := 1 - u; return 3*v*v*u*a + 3*v*u*u*b + u*u*u }
	low, high := float32(0), float32(1)
	for range 20 {
		if mid := (low + high) / 2; curve(mid, 0.4, 0.2) < part {
			low = mid
		} else {
			high = mid
		}
	}
	return curve(low, 0, 1)
}

// drawLoader draws the logo filling over and over. Still, it is simply full.
func drawLoader(p *ui.Painter, r ui.Rect, ghost ui.Color, moving bool) {
	up := float32(1)
	if moving {
		p.AnimationFrameRate(30)
		up = filled(float32(p.Now().UnixMilli()%fillTime.Milliseconds()) / float32(fillTime.Milliseconds()))
	}
	drawMark(p, r, ghost, up)
}

// drawMark draws the logo in r: its faint outline all over, and the logo itself
// from the bottom up to the share that is filled.
func drawMark(p *ui.Painter, r ui.Rect, ghost ui.Color, up float32) {
	p.Icon(markShape, r, ghost)
	bottom := r.Y + r.H*markBottom
	height := r.H * (markBottom - markTop) * up
	if height <= 0 {
		return
	}
	p.Clip(ui.Rect{X: r.X, Y: bottom - height, W: r.W, H: height}, 0, func() { p.Image(mark, r, ui.Contain) })
}

// The welcome's logo waits a moment, fills once and then lights up, and stays
// so.
const (
	helloWait = 250 * time.Millisecond
	helloFill = 1600 * time.Millisecond
	helloGlow = 900 * time.Millisecond
)

// helloAt is how full the welcome's logo is and how strong its glow, this long
// after it appeared.
func helloAt(passed time.Duration) (up, glow float32) {
	part := func(from, over time.Duration) float32 {
		return max(0, min(1, float32(passed-from)/float32(over)))
	}
	return filled(part(helloWait, helloFill)), filled(part(helloWait+helloFill, helloGlow))
}

// drawHello draws the welcome's logo in r, with its glow reaching around it.
func drawHello(p *ui.Painter, r ui.Rect, ghost ui.Color, passed time.Duration) {
	up, glow := helloAt(passed)
	if passed < helloWait+helloFill+helloGlow {
		p.AnimationFrame()
	}
	if glow > 0 {
		// The orange of the logo, around its middle rather than the box's.
		orange := ui.Hex("#F97316")
		x, y, reach := r.X+r.W*0.48, r.Y+r.H*(markTop+markBottom)/2, r.W*0.95
		p.FillRadialGradient(ui.Rect{X: x - reach, Y: y - reach, W: 2 * reach, H: 2 * reach}, ui.RadialGradient{
			// The zero Center is the middle of the rectangle.
			Radius: reach, Oklab: true, Stops: []ui.GradientStop{
				{At: 0, Color: orange.Alpha(0.55 * glow)},
				{At: 0.45, Color: orange.Alpha(0.2 * glow)},
				{At: 1, Color: orange.Alpha(0)},
			}}, 0)
	}
	drawMark(p, r, ghost, up)
}

// loader is the filling mark as an element.
func (a *App) loader(c *ui.Context, s theme.Scheme, key string, size float32) {
	moving := !a.still(c)
	ui.Box(c.Key(key)).Size(size, size).Shrink(0).Label("Loading").Draw(func(p *ui.Painter, r ui.Rect) {
		drawLoader(p, r, s.OnSurface.Alpha(0.16), moving)
	})
}

// waiting stands where a list will be.
func (a *App) waiting(c *ui.Context, s theme.Scheme, height float32) {
	ui.Column(c.Key("waiting")).Height(height).Center().Children(func() {
		a.loader(c, s, "loader", 52)
	})
}

// songOnItsWay says whether the play button should show the filling mark.
func (a *App) songOnItsWay() bool {
	if a.loading == 0 {
		a.fx.loading = time.Time{}
		return false
	}
	if a.fx.loading.IsZero() {
		a.fx.loading = time.Now()
	}
	return time.Since(a.fx.loading) >= loaderPatience
}

// blankIcon leaves the play button's icon out while the mark stands there.
var blankIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>`))

// loadingOn draws the filling mark on the play button, once the wait is long
// enough to be worth showing.
func (a *App) loadingOn(c *ui.Context, button ui.Element, size float32, ink ui.Color) {
	if !a.songOnItsWay() {
		return
	}
	moving := !a.still(c)
	button.DrawOver(func(p *ui.Painter, r ui.Rect) {
		side := size * 0.62
		drawLoader(p, ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}, ink.Alpha(0.24), moving)
	})
}
