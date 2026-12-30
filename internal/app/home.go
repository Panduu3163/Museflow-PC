package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

const shelfLimit = 20

var chips = []string{"All", "Albums", "Artists", "Liked"}

// home follows the Android home: chips, a recommended carousel, speed dial,
// then shelves made from what is on this PC.
func (a *App) home(c *ui.Context, s theme.Scheme) {
	a.header(c, s, "MuseFlow", func() {
		toolbar(c, s, "home-tools", func() {
			if a.canSignIn() {
				account := ui.ButtonBase(c.Key("account")).Size(36, 36).Radius(18).Center().Cursor(ui.CursorPointer).
					Label("Account").Tooltip("Account")
				account.Background(state(account, ui.Transparent, s.OnSurface))
				account.Children(func() {
					if a.account.signed {
						a.avatar(c, s, 28)
					} else {
						ui.Icon(c, icons.UserCircle).FontSize(19).TextColor(s.OnSurface)
					}
				})
				if account.Clicked() {
					a.navigate(pageSettings)
				}
			}
			if iconButton(c, "history", "Listening history", icons.ClockCounterClockwise, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.openStats(true)
			}
			if iconButton(c, "top", "Listening stats", icons.ChartBar, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.openStats(false)
			}
		})
	})
	a.needHome()
	mine := len(a.lists.all) > 0
	if !mine && !a.web() {
		a.welcome(c, s)
		return
	}
	ui.Scroll(c.Key("home")).TrackScroll(a.scrollFor(pageHome)).Grow(1).MinHeight(0).Scrollbars(true).Children(func() {
		// What a chip chooses eases in where the last choice was.
		// The chips stay where they are; what one chooses eases in under them.
		ui.Column(c).Gap(30).AlignItems(ui.Stretch).Children(func() {
			a.homeChips(c, s)
			a.easeIn(c, "home-"+itoa(a.chip)).Gap(30).Padding(0, 0, a.clearance(), 0).Children(func() {
				if a.web() && a.chip > 0 {
					a.onlineShelves(c, s, &a.mood, func() { a.chooseMood(a.chip) })
					return
				}
				if !mine {
					a.addYourMusic(c, s)
				}
				local := a.chip
				if a.web() {
					local = 0
				}
				// The chips without the internet narrow Home to one kind.
				switch local {
				case 0:
					a.personalHome(c, s)
				case 1:
					a.groupShelf(c, s, "albums", "Your albums", "Album", a.lists.albums, false)
				case 2:
					a.groupShelf(c, s, "artists", "Your artists", "Artist", a.lists.artists, true)
				case 3:
					if len(a.lists.liked) > 0 {
						a.trackShelf(c, s, "liked", "Liked songs", a.lists.liked)
					} else {
						text(c, "Songs you like appear here.", 14, 500, s.OnSurfaceVariant).PaddingX(pagePad)
					}
				}
			})
		})
	})
}

func (a *App) loadHome() {
	fetch(a, &a.feed, func(ctx context.Context) (ytm.Page, error) { return a.yt.Home(ctx, "") })
}

// needHome asks for the online home once, the first time it could be shown.
func (a *App) needHome() {
	if a.web() && !a.feed.started {
		a.loadHome()
	}
}

// chooseMood shows the home for one of its chips; zero is everything.
func (a *App) chooseMood(i int) {
	a.chip = i
	a.scrollFor(pageHome).Y = 0
	if i > 0 && i <= len(a.feed.value.Chips) {
		params := a.feed.value.Chips[i-1].Params
		a.mood.value = ytm.Page{}
		fetch(a, &a.mood, func(ctx context.Context) (ytm.Page, error) { return a.yt.Home(ctx, params) })
	}
}

// homeChips are the day's moods, or without the internet, filters over what
// is on this PC.
func (a *App) homeChips(c *ui.Context, s theme.Scheme) {
	ui.Row(c.Key("chips")).Gap(8).PaddingX(pagePad).Wrap().Children(func() {
		if !a.web() {
			for i, name := range chips {
				if chip(c, s, "chip-"+name, name, a.chip == i) {
					a.chip = i
				}
			}
			return
		}
		if chip(c, s, "chip-All", "All", a.chip == 0) {
			a.chip = 0
		}
		for i, m := range a.feed.value.Chips {
			if chip(c, s, "chip-"+m.Title, m.Title, a.chip == i+1) {
				a.chooseMood(i + 1)
			}
		}
	})
}

func (a *App) onlineShelves(c *ui.Context, s theme.Scheme, from *loaded[ytm.Page], retry func()) {
	// What was fetched before stays on screen while it is fetched anew.
	held := len(from.value.Sections) > 0
	switch {
	case from.busy && !held:
		a.waiting(c, s, 320)
	case from.problem != "" && !held:
		a.failed(c, s, from.problem, retry)
	default:
		for n, section := range from.value.Sections {
			a.webShelf(c, s, "home"+itoa(a.chip)+"-"+itoa(n)+section.Title, section)
		}
	}
}

// addYourMusic invites a folder while the home shows only online music.
func (a *App) addYourMusic(c *ui.Context, s theme.Scheme) {
	ui.Row(c.Key("add-yours")).Margin(0, pagePad).Padding(14, 14, 14, 22).Gap(14).AlignItems(ui.Center).
		Radius(theme.RadiusXL).Background(s.SurfaceHigh).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
			line(c, "Your own music", 15, 800, s.OnSurface)
			line(c, "Add a folder to play what is on this PC.", 12.5, 500, s.OnSurfaceVariant)
		})
		if button(c, "home-add", "Add music folder", icons.FolderPlus, s.Primary, s.OnPrimary).Clicked() {
			a.addFolder()
		}
	})
}

func (a *App) welcome(c *ui.Context, s theme.Scheme) {
	ui.Column(c).Grow(1).Center().Gap(14).Padding(0, pagePad, a.clearance(), pagePad).Children(func() {
		ui.Box(c).Size(120, 120).Radius(theme.RadiusXXL).Center().Background(s.PrimaryContainer).Children(func() {
			ui.Image(c, mark).Size(72, 72)
		})
		ui.Box(c).Height(6)
		poster(c, "Your music, your flow", 40, s.OnSurface)
		text(c, "Choose a folder of music on this PC to start.", 15, 500, s.OnSurfaceVariant)
		ui.Box(c).Height(8)
		if button(c, "welcome-add", "Add music folder", icons.FolderPlus, s.Primary, s.OnPrimary).Clicked() {
			a.addFolder()
		}
	})
}

// recommended is the carousel of large covers, the first one wider. The
// recommended is the carousel of large covers, the first one wider. The
// arrows move another cover into the large place, and it moves on by, and it moves on by
// itself while the pointer is elsewhere.
func (a *App) recommended(c *ui.Context, s theme.Scheme) {
	scroll := a.shelfScroll["picks"]
	if scroll == nil {
		scroll = &ui.ScrollState{}
		a.shelfScroll["picks"] = scroll
	}
	a.tasteNow()
	picks := a.heroSongs()
	if len(picks) == 0 {
		return
	}
	a.fx.featured = max(0, min(a.fx.featured, len(picks)-1))
	// show brings cover i to the large place.
	show := func(i int) {
		a.fx.featured, a.fx.turned = i, time.Now()
		scroll.ScrollTo(0, 0, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond}})
		c.Invalidate()
	}
	ui.Column(c.Key("featured")).Shrink(0).Children(func() {
		frame := ui.Box(c).Height(292).Shrink(0)
		if !a.still(c) && len(picks) > 1 {
			const turn = 7 * time.Second
			switch {
			case a.fx.turned.IsZero() || frame.Hovered():
				a.fx.turned = time.Now()
			case time.Since(a.fx.turned) >= turn:
				show((a.fx.featured + 1) % len(picks))
			}
			c.After(turn)
		}
		at := a.fx.featured
		frame.Children(func() {
			row := ui.ScrollHorizontal(c.Key("picks")).TrackScroll(scroll).Scrollbars(false).Gap(14).PaddingX(pagePad).
				Absolute().Left(0).Right(0).Top(0).Height(292)
			row.Children(func() {
				// Only as many as the window can show are built.
				width, _ := c.Size()
				for i := range min(len(picks), int(width/228)+3) {
					if t, ok := a.track(picks[(at+i)%len(picks)]); ok {
						a.hero(c, s, t, i == 0)
					}
				}
			})
			ui.Box(c.Key("back")).Absolute().Left(pagePad - 16).Top(124).Children(func() {
				if arrow(c, s, "featured-back", "Previous cover", icons.CaretLeft, 44, at > 0) {
					show(at - 1)
				}
			})
			ui.Box(c.Key("on")).Absolute().Right(pagePad - 16).Top(124).Children(func() {
				if arrow(c, s, "featured-on", "Next cover", icons.CaretRight, 44, at < len(picks)-1) {
					show(at + 1)
				}
			})
		})
	})
}

func (a *App) hero(c *ui.Context, s theme.Scheme, t library.Track, first bool) {
	width := float32(214)
	if first {
		width = 460
	}
	card := ui.ButtonBase(c.Key("hero-"+itoa(t.ID))).Size(width, 292).Shrink(0).Radius(theme.RadiusXXL).Clip().
		Cursor(ui.CursorPointer).Label(t.Title)
	if !a.still(c) {
		card.Transition(ui.ElementTransition{Animation: &ui.Smooth, Position: true, Size: true})
	}
	a.rightMenu(c, card, a.cardSongMenu(c, t))
	hovered := card.Hovered() || card.FocusWithin()
	grow := card.Spring("grow", boolTo(hovered), ui.SpringOptions{Duration: 500 * time.Millisecond})
	play := false
	card.Children(func() {
		art := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		art.Scale(1+0.04*grow, 1+0.04*grow)
		art.Children(func() { a.cover(c, t, width, 292, theme.RadiusXXL, 640) })
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(170).PassThrough().
			Gradient(black.Alpha(0), black.Alpha(0.86), 180)
		ui.Column(c).Absolute().Left(20).Right(84).Bottom(18).Gap(2).PassThrough().Children(func() {
			if first {
				line(c, "Recommended for today", 12, 700, white.Alpha(0.85))
				line(c, t.Title, 26, 800, white)
			} else {
				line(c, t.Title, 16, 800, white)
			}
			line(c, t.Artist, 13, 500, white.Alpha(0.82))
		})
		ui.Box(c).Absolute().Right(16).Bottom(16).Children(func() {
			play = playDot(c, "play", s, 52, first || hovered, "Play "+t.Title)
		})
	})
	if card.Clicked() || play {
		a.playCard([]int{t.ID}, t.ID)
	}
}

// speedDial is a compact grid of what gets played most.
func (a *App) speedDial(c *ui.Context, s theme.Scheme) {
	ids := a.lists.top
	if len(ids) < 6 {
		ids = a.lists.recent
	}
	ids = ids[:min(9, len(ids))]
	if len(ids) == 0 {
		return
	}
	ui.Column(c.Key("speed")).Gap(12).PaddingX(pagePad).Children(func() {
		line(c, "Speed dial", 21, 800, s.OnSurface)
		for row := 0; row < len(ids); row += 3 {
			ui.Row(c.Key(row)).Gap(10).Children(func() {
				for i := row; i < row+3; i++ {
					if i >= len(ids) {
						ui.Box(c).Grow(1).Basis(0)
						continue
					}
					a.dialTile(c, s, ids, ids[i])
				}
			})
		}
	})
}

func (a *App) dialTile(c *ui.Context, s theme.Scheme, ids []int, id int) {
	t, ok := a.track(id)
	if !ok {
		return
	}
	tile := ui.ButtonBase(c.Key("dial-" + itoa(id))).Row().Grow(1).Basis(0).MinWidth(0).Height(64).Gap(12).
		AlignItems(ui.Center).Radius(theme.RadiusMedium).Clip().Cursor(ui.CursorPointer).Label(t.Title)
	tile.Background(state(tile, s.SurfaceHigh, s.OnSurface))
	a.rightMenu(c, tile, a.cardSongMenu(c, t))
	hovered := tile.Hovered() || tile.FocusWithin()
	play := false
	tile.Children(func() {
		a.cover(c, t, 64, 64, 0, 128)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
			color := s.OnSurface
			if id == a.current {
				color = s.Primary
			}
			line(c, t.Title, 13.5, 700, color)
			line(c, t.Artist, 12, 500, s.OnSurfaceVariant)
		})
		ui.Box(c).PaddingRight(10).Children(func() {
			play = playDot(c, "play", s, 36, hovered, "Play "+t.Title)
		})
	})
	if tile.Clicked() || play {
		a.playCard(ids, id)
	}
}

func (a *App) trackShelf(c *ui.Context, s theme.Scheme, key, title string, ids []int) {
	if len(ids) == 0 {
		return
	}
	a.shelf(c, s, key, title, min(shelfLimit, len(ids)), func(i int) {
		t, ok := a.track(ids[i])
		if !ok {
			return
		}
		open, play := a.card(c, s, key+"-"+itoa(t.ID), t.Title, t.Artist, t, 172, false, a.cardSongMenu(c, t))
		if open || play {
			a.playCard(ids, t.ID)
		}
	})
}

func (a *App) groupShelf(c *ui.Context, s theme.Scheme, key, title, kind string, groups []group, round bool) {
	if len(groups) == 0 {
		return
	}
	a.shelf(c, s, key, title, min(shelfLimit, len(groups)), func(i int) {
		g := groups[i]
		t, ok := a.track(g.ids[0])
		if !ok {
			return
		}
		detail := g.detail
		if detail == "" {
			detail = songs(len(g.ids))
		}
		size := float32(172)
		if round {
			size = 156
		}
		open, play := a.card(c, s, key+"-"+g.name+"\x00"+g.detail, g.name, detail, t, size, round, a.groupMenu(c, g, round))
		switch {
		case play:
			a.playList(g.ids, 0)
		case open:
			a.open(kind, g)
		}
	})
}

func songs(n int) string {
	if n == 1 {
		return "1 song"
	}
	return itoa(n) + " songs"
}
