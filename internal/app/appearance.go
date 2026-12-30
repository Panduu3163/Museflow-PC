package app

import (
	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

// Appearance settings, with what each choice looks like beside it, as the
// Android app's live previews do.

// setLook changes how the app is drawn and keeps it.
func (a *App) setLook(change func(l *library.Look)) {
	settings := a.lib.Settings()
	change(&settings.Look)
	a.lib.SetSettings(settings)
	a.save()
}

// sampleTrack is the song previews are made from: the current one, or a
// made-up one.
func (a *App) sampleTrack() library.Track {
	if t, ok := a.track(a.current); ok {
		return t
	}
	return library.Track{ID: -1 << 30, Title: "MuseFlow", Artist: "Aurora", Album: "Violet"}
}

var palettes = []struct{ key, name, about string }{
	{"", "Tonal spot", "Calm and balanced"}, {"vibrant", "Vibrant", "Bold and tinted"},
	{"expressive", "Expressive", "Accents drift away"}, {"glow", "Gradient", "A wider glow"},
	{"neutral", "Neutral", "A trace of colour"}, {"mono", "Monochrome", "No colour at all"},
}

// paletteTiles shows each palette in the colour now in use.
func (a *App) paletteTiles(c *ui.Context, s theme.Scheme) {
	look := a.lib.Settings().Look
	chosen := look.Palette
	if look.Mono {
		chosen = "mono"
	}
	_, key := a.themeFor(a.isDark())
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for _, p := range palettes {
			shown := theme.Styled(key.seed, s.Dark, p.key)
			if p.key == "mono" {
				shown = theme.New(ui.Hex("#808080"), s.Dark)
			}
			tile := ui.ButtonBase(c.Key("palette-" + p.name)).Column().Width(132).Gap(4).Padding(10).Radius(theme.RadiusMedium).
				AlignItems(ui.Start).Cursor(ui.CursorPointer).Label(p.name + " palette").Background(shown.SurfaceHigh)
			border := ui.Transparent
			if chosen == p.key {
				border = s.Primary
			}
			tile.Border(2, border)
			pressed(tile, 0.95)
			tile.Children(func() {
				ui.Row(c).Gap(5).Children(func() {
					for i, dot := range []ui.Color{shown.Primary, shown.SecondaryContainer, shown.Tertiary} {
						ui.Box(c.Key(i)).Size(16, 16).Radius(8).Background(dot)
					}
				})
				line(c, p.name, 12.5, 800, shown.OnSurface)
				line(c, p.about, 11, 600, shown.OnSurfaceVariant)
			})
			if tile.Clicked() {
				a.setLook(func(l *library.Look) {
					l.Mono = p.key == "mono"
					if !l.Mono {
						l.Palette = p.key
					}
				})
			}
		}
	})
}
