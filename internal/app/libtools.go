package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// The Library's tabs and the controls over its song lists, as PC players lay
// them out: tabs to change what is shown, then one bar to play, narrow, find
// and sort, and column headings that sort when clicked. The bar stays at the
// top while the songs scroll.

type underline struct{}

// tabStrip is the Library's sections, with a line that slides to the chosen
// one.
func (a *App) tabStrip(c *ui.Context, s theme.Scheme) {
	counts := map[libraryTab]int{tabSongs: len(a.lists.all), tabAlbums: len(a.lists.albums), tabArtists: len(a.lists.artists),
		tabLiked: len(a.lists.liked), tabPlaylists: len(a.lists.playlists), tabDownloads: len(a.lists.downloads)}
	ui.Row(c.Key("tabs")).Gap(4).Wrap().BorderColor(s.OutlineVariant).Children(func() {
		for i, name := range a.libraryTabs() {
			tab := libraryTab(i)
			if tab == tabAccount && !a.account.signed {
				continue
			}
			chosen := a.tab == tab
			b := ui.ButtonBase(c.Key("tab-"+name)).Column().Padding(8, 12, 0, 12).Gap(8).Radius(theme.RadiusSmall).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(name)
			b.Background(state(b, ui.Transparent, s.OnSurface))
			b.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ink := s.OnSurfaceVariant
					if chosen {
						ink = s.OnSurface
					}
					line(c, name, 14, 800, ink)
					if n := counts[tab]; n > 0 {
						line(c, grouped(n), 11.5, 700, s.OnSurfaceVariant.Alpha(0.8))
					}
				})
				bar := ui.Box(c.Key("line")).Height(3).Radius(2).AlignSelf(ui.Stretch)
				if chosen {
					bar.Background(s.Primary)
					if !a.still(c) {
						bar.Transition(ui.ElementTransition{Animation: &ui.Snappy, Match: underline{}})
					}
				}
			})
			if b.Clicked() {
				a.tab, a.listFilter = tab, ""
			}
		}
	})
}

// sortable says whether a list's order is the listener's to choose. Recent and
// Top are what they are because of their order.
func (a *App) sortable() bool {
	return a.tab == tabSongs || a.tab == tabLiked || a.tab == tabDownloads
}

// sortBy orders by a column; asking for the order in use turns it around.
func (a *App) sortBy(order string) {
	settings := a.lib.Settings()
	if settings.Sort == order {
		settings.SortDown = !settings.SortDown
	} else {
		settings.Sort, settings.SortDown = order, false
	}
	a.lib.SetSettings(settings)
	a.changed()
}

// sortArrow points the way the values run down the list.
func (a *App) sortArrow() string {
	settings := a.lib.Settings()
	down := settings.SortDown
	if settings.Sort == "added" {
		down = !down // newest first is the natural way for dates
	}
	if down {
		return "↓"
	}
	return "↑"
}

// matching narrows ids to the songs that hold every word typed.
func (a *App) matching(ids []int) []int {
	words := strings.Fields(strings.ToLower(a.listFilter))
	if len(words) == 0 {
		return ids
	}
	// Typing is rare beside drawing, so the answer is kept until something
	// changes.
	key := a.listFilter + "|" + itoa(int(a.tab)) + "|" + itoa(a.shownFrom) + "|" + itoa(a.generation) + "|" + itoa(len(ids))
	if key == a.filtered.key {
		return a.filtered.ids
	}
	var out []int
	for _, id := range ids {
		t, ok := a.track(id)
		if !ok {
			continue
		}
		text := strings.ToLower(t.Title + " " + t.Artist + " " + t.Album)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			out = append(out, id)
		}
	}
	a.filtered.key, a.filtered.ids = key, out
	return out
}

// listBar is the pinned bar over a list of songs.
func (a *App) listBar(c *ui.Context, s theme.Scheme, ids []int) {
	width, _ := c.Size()
	bar := ui.Column(c.Key("list-bar")).Gap(8).Padding(10, pagePad, 6, pagePad)
	// Solid, since songs scroll under it, but lit as the page is.
	glow := a.lib.Settings().Look.Palette == "glow"
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, s.Surface, 0)
		paintAurora(p, a.sheet, r, 0, s, glow)
	})
	bar.Children(func() {
		ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
			if button(c, "list-play", "Play", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() && len(ids) > 0 {
				a.playList(ids, 0)
			}
			if button(c, "list-shuffle", "Shuffle", icons.Shuffle, s.SurfaceHighest, s.OnSurface).Clicked() && len(ids) > 0 {
				a.playList(a.shuffled(ids), 0)
			}
			if a.tab == tabSongs && len(a.lists.onPC) > 0 && len(a.lists.online) > 0 {
				a.sourceSwitch(c, s)
			}
			ui.Spacer(c)
			box := ui.Row(c.Key("find")).Width(max(170, min(280, width*0.2))).Height(38).Padding(0, 8, 0, 14).Gap(8).
				AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHigh)
			box.Children(func() {
				ui.Icon(c, icons.MagnifyingGlass).FontSize(16).TextColor(s.OnSurfaceVariant)
				ui.TextInputBase(c.Key("list-filter"), &a.listFilter).Grow(1).MinWidth(0).FontSize(13.5).
					TextColor(s.OnSurface).Label("Filter this list").Placeholder("Filter this list")
				if a.listFilter != "" && iconButton(c, "list-clear", "Clear filter", icons.X, 28, s.OnSurfaceVariant, ui.Transparent).Clicked() {
					a.listFilter = ""
				}
			})
			if a.sortable() {
				a.sortMenu(c, s)
			}
		})
		a.columns(c, s)
	})
}

// sourceSwitch is one control with three places, the chosen one filled.
func (a *App) sourceSwitch(c *ui.Context, s theme.Scheme) {
	ui.Row(c.Key("source")).Padding(3).Gap(2).Radius(theme.RadiusFull).Background(s.SurfaceHigh).Children(func() {
		for i, o := range []struct {
			label string
			n     int
		}{{"All", len(a.lists.all)}, {"On this PC", len(a.lists.onPC)}, {"Online", len(a.lists.online)}} {
			chosen := a.shownFrom == i
			b := ui.ButtonBase(c.Key("source-" + o.label)).Row().Height(32).PaddingX(12).Gap(6).Radius(theme.RadiusFull).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(o.label)
			fill := state(b, ui.Transparent, s.OnSurface)
			if chosen {
				fill = s.PrimaryContainer
			}
			b.Background(b.AnimateColor("fill", fill, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}))
			b.Children(func() {
				ink := s.OnSurfaceVariant
				if chosen {
					ink = s.OnPrimaryContainer
				}
				line(c, o.label, 12.5, 800, ink)
				line(c, grouped(o.n), 11, 700, ink.Alpha(0.7))
			})
			if b.Clicked() {
				a.shownFrom = i
			}
		}
	})
}

func (a *App) sortMenu(c *ui.Context, s theme.Scheme) {
	current := a.lib.Settings().Sort
	label := "Title"
	for _, o := range sortOrders {
		if o.key == current {
			label = o.label
		}
	}
	b := ui.ButtonBase(c.Key("sort")).Row().Height(38).PaddingX(14).Gap(8).Radius(theme.RadiusFull).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Label("Sort").Tooltip("Sort by")
	b.Background(state(b, s.SurfaceHigh, s.OnSurface))
	b.Children(func() {
		line(c, label+" "+a.sortArrow(), 12.5, 800, s.OnSurface)
		ui.Icon(c, icons.CaretDown).FontSize(12).TextColor(s.OnSurfaceVariant)
	})
	a.dropMenu(c, b, func(m *ui.Menu) {
		for _, o := range sortOrders {
			name := o.label
			if o.key == current {
				name += "  " + a.sortArrow()
			}
			if m.Item(name).Chosen() {
				a.sortBy(o.key)
			}
		}
	})
}

// columns name what each part of a row holds, and sort by it.
func (a *App) columns(c *ui.Context, s theme.Scheme) {
	width, _ := c.Size()
	sortable := a.sortable()
	current := a.lib.Settings().Sort
	heading := func(label, shown, order string) {
		b := ui.ButtonBase(c.Key("column-" + label)).Height(24).Radius(6).Label(label).Row().AlignItems(ui.Center).Gap(3).Shrink(0)
		ink := s.OnSurfaceVariant
		on := sortable && current == order
		if sortable {
			b.Cursor(ui.CursorPointer).PaddingX(6)
			if label == "Length" {
				b.PaddingX(2)
			}
			b.Background(state(b, ui.Transparent, s.OnSurface))
		}
		if on {
			ink = s.Primary
		}
		b.Children(func() {
			line(c, upper(shown), 10.5, 800, ink).LetterSpacing(1)
			if on {
				line(c, a.sortArrow(), 11, 800, ink)
			}
		})
		if b.Clicked() && sortable {
			a.sortBy(order)
		}
	}
	// The same widths as a song's row, so that each heading sits over its
	// column.
	ui.Row(c.Key("columns")).Gap(14).AlignItems(ui.Center).BorderColor(s.OutlineVariant).Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(2).AlignItems(ui.Center).PaddingLeft(54).Children(func() {
			heading("Title", "Title", "")
			line(c, "/", 10.5, 700, s.OnSurfaceVariant.Alpha(0.5))
			heading("Artist", "Artist", "artist")
		})
		if width > 1100 {
			ui.Row(c).Width(220).Shrink(0).Children(func() { heading("Album", "Album", "album") })
		}
		ui.Box(c).Width(34).Shrink(0)
		ui.Row(c).Width(44).Shrink(0).Justify(ui.End).Children(func() { heading("Length", "Time", "length") })
		ui.Box(c).Width(34).Shrink(0)
	})
}
