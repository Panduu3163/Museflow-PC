package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// Clicking the icon by the clock opens a small player beside it, with the
// volume and what comes next or the words, as Echo Music's does. It closes like
// a menu when something else is clicked.

const (
	trayWidth  = 340
	trayHeight = 540
	// The queue's rows shown: what is further off is looked at in the app.
	trayQueue = 30
)

type trayPlayer struct {
	win *mygo.Window
	// closed is when it last went, so that the click on the icon that closed it
	// does not open it again.
	closed time.Time
	words  bool
	scroll ui.ScrollState
	// back brings the app forward.
	back func()
}

// openTrayPlayer shows the player beside the tray icon, or puts it away.
func (a *App) openTrayPlayer(tray *mygo.Tray) {
	p := &a.tray
	if p.win != nil {
		p.win.Close()
		return
	}
	if time.Since(p.closed) < 400*time.Millisecond {
		return
	}
	w := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: tray, Placement: mygo.PlacementTop, Gap: 8, Width: trayWidth, Height: trayHeight,
		Focusable: true, Shadow: true, CornerRadius: int(theme.RadiusXL), Content: ui.View(a.trayView),
	})
	p.win = w
	w.OnClosed(func() {
		if p.win == w {
			p.win, p.closed = nil, time.Now()
		}
	})
}

// trayView is the player's content.
func (a *App) trayView(c *ui.Context) {
	defer guard("the tray player")
	s := a.applyTheme(c)
	if c.Shortcut(0, ui.KeySpace) {
		a.toggle()
	}
	root := ui.Column(c).Fill().Padding(14).Gap(10).Background(s.Surface)
	t, loaded := a.track(a.current)
	root.Children(func() {
		ui.Row(c.Key("tray-top")).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Image(c, mark).Size(18, 18)
			line(c, "MuseFlow", 12, 800, s.OnSurfaceVariant).Grow(1)
			if button(c, "tray-open", "Open MuseFlow", icons.CornersOut, s.SurfaceHighest, s.OnSurface).Clicked() && a.tray.back != nil {
				a.tray.back()
			}
		})
		if !loaded {
			ui.Column(c).Grow(1).Center().Gap(14).Children(func() {
				text(c, "Nothing is playing.", 14, 600, s.OnSurfaceVariant)
				if len(a.lists.all) > 0 && button(c, "tray-start", "Play your songs", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() {
					a.toggle()
				}
			})
			return
		}
		ui.Row(c.Key("tray-song")).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.cover(c, t, 60, 60, theme.RadiusMedium, 128)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
				a.sliding(c, "tray-name", t.Title, 15, 800, s.OnSurface, false)
				line(c, t.Artist, 12.5, 600, s.OnSurfaceVariant)
			})
			heart, color := icons.Heart, s.OnSurface
			if t.Liked {
				heart, color = icons.HeartFill, s.Primary
			}
			if iconButton(c, "tray-like", likeLabel(t), heart, 36, color, ui.Transparent).Clicked() {
				a.like(t.ID)
			}
		})
		a.seekBar(c, s, t, "mini-seek", s.Primary)
		a.transport(c, s, 40, 10)
		ui.Row(c.Key("tray-volume")).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.volumeControl(c, s, 200)
		})
		ui.Row(c.Key("tray-tabs")).Gap(6).Children(func() {
			if smallChip(c, s, "tray-next", "Up next", !a.tray.words) {
				a.tray.words, a.tray.scroll.Y = false, 0
			}
			if smallChip(c, s, "tray-words", "Lyrics", a.tray.words) {
				a.tray.words = true
			}
		})
		ui.Scroll(c.Key("tray-list")).TrackScroll(&a.tray.scroll).Grow(1).MinHeight(0).Children(func() {
			if a.tray.words {
				a.trayWords(c, s, t)
			} else {
				a.trayNext(c, s)
			}
		})
	})
}

// trayNext lists what follows.
func (a *App) trayNext(c *ui.Context, s theme.Scheme) {
	places := a.comingUp()
	if len(places) == 0 {
		text(c, "Nothing else is queued.", 13, 500, s.OnSurfaceVariant).Padding(8)
		return
	}
	ui.Column(c).Gap(2).Children(func() {
		for _, at := range places[:min(len(places), trayQueue)] {
			if at >= len(a.queue) {
				continue
			}
			t, ok := a.track(a.queue[at])
			if !ok {
				continue
			}
			row := ui.ButtonBase(c.Key("tray-row-"+itoa(at)+"-"+itoa(t.ID))).Row().Height(46).Gap(10).Padding(0, 6).
				AlignItems(ui.Center).Radius(theme.RadiusSmall).Cursor(ui.CursorPointer).Label(t.Title)
			row.Background(state(row, ui.Transparent, s.OnSurface))
			row.Children(func() {
				a.cover(c, t, 34, 34, 6, 128)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
					line(c, t.Title, 13, 700, s.OnSurface)
					line(c, t.Artist, 11.5, 500, s.OnSurfaceVariant)
				})
			})
			if row.Clicked() {
				a.playIndex(at)
			}
		}
	})
}

// trayWords shows the line being sung and those around it, or, for words
// without times, all of them.
func (a *App) trayWords(c *ui.Context, s theme.Scheme, t library.Track) {
	a.loadLyrics(t)
	if a.loading == 0 {
		a.findLyrics(t)
	}
	words := a.lyricsNow.lyrics
	if len(words.Lines) == 0 {
		ui.Column(c).Gap(12).AlignItems(ui.Center).Padding(20).Children(func() {
			message := "No lyrics for this song."
			if a.lyricsNow.loading {
				a.loader(c, s, "loader", 40)
				message = "Looking for lyrics…"
			}
			text(c, message, 13, 600, s.OnSurfaceVariant)
		})
		return
	}
	now := words.At(a.position())
	from, to := 0, len(words.Lines)
	if words.Synced {
		from = max(0, now-1)
		to = min(to, from+6)
	}
	ui.Column(c).Gap(8).Padding(4, 6).Children(func() {
		for i := from; i < to; i++ {
			size, ink := float32(13), s.OnSurface.Alpha(0.55)
			if !words.Synced {
				ink = s.OnSurface.Alpha(0.85)
			} else if i == now {
				size, ink = 17, s.OnSurface
			}
			text(c.Key("tray-line-"+itoa(i)), words.Lines[i].Text, size, 700, ink)
		}
	})
}
