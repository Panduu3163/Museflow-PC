package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/theme"
)

// Arrows that say whether there is more music that way: lit and glowing when
// there is, faint when there is not.

// arrow is one such button and reports a press that leads somewhere. It stays
// where it is and can still take the keyboard at an end, so that nothing
// jumps about.
func arrow(c *ui.Context, s theme.Scheme, key, label string, icon *ui.SVG, size float32, lit bool) bool {
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(theme.RadiusFull).Center().Shrink(0).Label(label).Tooltip(label)
	strength := b.AnimateTo("lit", boolTo(lit), ui.Animation{Duration: 220 * time.Millisecond, NonMotion: true})
	fill := s.SurfaceHigh.Alpha(0.55).Mix(s.PrimaryContainer, strength)
	ink := s.OnSurface.Alpha(0.28).Mix(s.OnPrimaryContainer, strength)
	if lit {
		b.Cursor(ui.CursorPointer)
		b.Background(state(b, fill, ink))
		pressed(b, 0.88)
	} else {
		b.Background(fill)
	}
	if strength > 0.05 {
		b.Shadow(0, 0, 16*strength, 1, s.Primary.Alpha(0.55*strength))
	}
	b.Children(func() { ui.Icon(c, icon).FontSize(size * 0.5).TextColor(ink) })
	return b.Clicked() && lit
}

// ends says whether a sideways row can move back and on.
func ends(scroll *ui.ScrollState) (back, on bool) {
	return scroll.X > 1, scroll.X < scroll.MaxX-1
}

// measured asks for one more frame when a row is first laid out, or after the
// window changes width: how far it can scroll is only known after layout.
func (a *App) measured(c *ui.Context, key string) {
	width, _ := c.Size()
	if a.fx.widths == nil {
		a.fx.widths = map[string]float32{}
	}
	if a.fx.widths[key] != width {
		a.fx.widths[key] = width
		c.After(30 * time.Millisecond)
	}
}

// pageStep is how far one press of a shelf's arrow goes: most of what is in
// view.
func pageStep(c *ui.Context) float32 {
	width, _ := c.Size()
	return max(360, (width-railWidth-2*pagePad)*0.8)
}
