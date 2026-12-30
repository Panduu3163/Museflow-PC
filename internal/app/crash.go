package app

import (
	"fmt"
	"log"
	"runtime"
	"runtime/debug"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// A fault while the screen is being drawn would end the app, and the music with
// it. It is caught, as Echo Music Desktop catches it: the screen says what
// happened, the song goes on, and Home is a press away.

type fault struct {
	message, details string
}

// view draws the window, or what went wrong with drawing it.
func (a *App) view(c *ui.Context) {
	if a.fault != nil {
		a.faultView(c, a.applyTheme(c))
		return
	}
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		message, stack := fmt.Sprint(v), debug.Stack()
		log.Printf("drawing the window failed: %s\n%s", message, stack)
		a.fault = &fault{message: message, details: fmt.Sprintf("MuseFlow on %s/%s, %s\nWhile drawing %s: %s\n\n%s",
			runtime.GOOS, runtime.GOARCH, runtime.Version(), a.where(), message, stack)}
		c.Invalidate()
	}()
	a.screen(c)
}

// where names what was on screen, for the report.
func (a *App) where() string {
	key, _ := a.place()
	switch {
	case a.fx.ambient:
		return "ambient mode"
	case a.replay.open:
		return "Wrapped"
	case a.now.open:
		return "the full player"
	}
	return key
}

// recovered goes back to Home, closing whatever was over the page.
func (a *App) recovered() {
	a.fault = nil
	a.now.open, a.now.closing, a.replay.open, a.fx.ambient = false, false, false, false
	a.settingsQuery, a.details.open = "", false
	a.navigate(pageHome)
}

func (a *App) faultView(c *ui.Context, s theme.Scheme) {
	f := a.fault
	ui.Column(c.Key("fault")).Fill().Background(s.Background).Center().Padding(32).Children(func() {
		ui.Column(c).Width(520).Gap(14).Padding(28).Radius(theme.RadiusXL).Background(s.SurfaceLow).AlignItems(ui.Stretch).Children(func() {
			ui.Icon(c, icons.Info).FontSize(28).TextColor(s.Primary)
			line(c, "MuseFlow hit a problem", 22, 800, s.OnSurface)
			text(c, "This screen could not be drawn. Your music keeps playing, and the details are in the log.", 14, 500, s.OnSurfaceVariant).LineHeight(1.45)
			text(c, f.message, 12.5, 600, s.OnSurface).MaxLines(4).Padding(12, 14, 12, 14).Radius(theme.RadiusMedium).Background(s.SurfaceHighest)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if a.current != 0 {
					label, icon := "Play", icons.PlayFill
					if a.player.Playing() {
						label, icon = "Pause", icons.PauseFill
					}
					if button(c, "fault-toggle", label, icon, s.SurfaceHighest, s.OnSurface).Clicked() {
						a.toggle()
					}
				}
				ui.Box(c).Grow(1)
				if button(c, "fault-copy", "Copy details", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
					c.WriteClipboard(f.details)
				}
				if button(c, "fault-home", "Back to Home", nil, s.Primary, s.OnPrimary).Clicked() {
					a.recovered()
					c.Invalidate()
				}
			})
		})
	})
}
