package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

const (
	miniWidth  = 380
	miniHeight = 256
)

// miniState is the small window that stays above other programs.
type miniState struct {
	// open shows it and hides the app; back does the reverse.
	open, back func()
	win        *mygo.Window
}

var miniIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"><path d="M3 5.5h18v13H3z"/><path d="M12 12h6.5v4H12z" fill="currentColor"/></svg>`))

// redraw asks for both windows to be drawn again.
func (a *App) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.mini.win != nil {
		a.mini.win.Invalidate()
	}
	if a.tray.win != nil {
		a.tray.win.Invalidate()
	}
}

// joinMini lets the player shrink to a window of its own.
func (a *App) joinMini() {
	showApp := func() {
		a.win.Show()
		a.win.Focus()
	}
	a.mini.back = func() {
		if w := a.mini.win; w != nil {
			w.Close() // the close brings the app back
			return
		}
		showApp()
	}
	a.mini.open = func() {
		if a.mini.win != nil {
			a.mini.win.Focus()
			return
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "MuseFlow mini player", Width: miniWidth, Height: miniHeight, StateKey: "miniplayer",
			AlwaysOnTop: true, DisableResize: true, DisableMaximize: true, DisableMinimize: true,
			TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(a.miniView),
		})
		a.mini.win = w
		w.OnClosed(func() {
			if a.mini.win == w {
				a.mini.win = nil
			}
			showApp()
		})
		a.win.Hide()
	}
}

// miniView is the mini player: the song, where it is, and the transport.
func (a *App) miniView(c *ui.Context) {
	s := a.applyTheme(c)
	if c.Shortcut(0, ui.KeySpace) {
		a.toggle()
	}
	if c.Shortcut(0, ui.KeyEscape) && a.mini.back != nil {
		a.mini.back()
	}
	root := ui.Column(c).Fill().Padding(0, 14, 12, 14).Gap(8).Background(s.Surface)
	t, playing := a.track(a.current)
	if playing {
		sf := a.newSurface(c, s, root, t, a.lib.Settings().Look.Bar, false)
		sf.name = "window"
		root.Draw(func(p *ui.Painter, r ui.Rect) { a.paint(p, r, sf) })
	}
	root.Children(func() {
		bar := c.TitleBar()
		ui.Row(c.Key("mini-top")).Height(36).Shrink(0).PaddingLeft(bar.Left).PaddingRight(bar.Right).Gap(6).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Image(c, mark).Size(18, 18)
			line(c, "MuseFlow", 12, 800, s.OnSurfaceVariant).Grow(1)
			if iconButton(c, "mini-back", "Back to the app", icons.CornersOut, 30, s.OnSurface, ui.Transparent).Clicked() && a.mini.back != nil {
				a.mini.back()
			}
		})
		if !playing {
			ui.Column(c).Grow(1).Center().Children(func() { text(c, "Nothing is playing.", 14, 600, s.OnSurfaceVariant) })
			return
		}
		ui.Row(c.Key("mini-song")).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.cover(c, t, 58, 58, theme.RadiusMedium, 128)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
				a.sliding(c, "mini-name", t.Title, 14.5, 800, s.OnSurface, false)
				if a.loading == t.ID {
					line(c, "Loading…", 12.5, 700, s.Primary)
				} else {
					line(c, t.Artist, 12.5, 600, s.OnSurface.Alpha(0.72))
				}
			})
			heart, color := icons.Heart, s.OnSurface
			if t.Liked {
				heart, color = icons.HeartFill, s.Primary
			}
			if iconButton(c, "mini-like", likeLabel(t), heart, 36, color, ui.Transparent).Clicked() {
				a.like(t.ID)
			}
		})
		a.seekBar(c, s, t, "mini-seek", s.Primary)
		a.transport(c, s, 40, 10)
		ui.Row(c.Key("mini-volume")).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.volumeControl(c, s, 220)
		})
	})
}
