package app

import (
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

type chartState struct {
	data  loaded[ytm.Charts]
	tab   int // a chart list, or one past them for artists
	lists map[string]*loaded[ytm.Page]
	list  *ui.ListState
}

type dropState struct {
	data, followed loaded[[]ytm.Section]
	kind           int // everything, singles, albums
	list           *ui.ListState
}

var (
	rose = ui.Hex("#e5484d")
	leaf = ui.Hex("#2fbf71")
)

func (a *App) openCharts() {
	a.page, a.filter, a.pages = pageCharts, nil, nil
	if !a.charts.data.started || a.charts.data.problem != "" {
		a.loadCharts(a.lib.Settings().ChartCountry)
	}
}

func (a *App) loadCharts(country string) {
	a.charts.tab, a.charts.lists, a.charts.list = 0, map[string]*loaded[ytm.Page]{}, &ui.ListState{}
	fetch(a, &a.charts.data, func(ctx context.Context) (ytm.Charts, error) { return a.yt.Charts(ctx, country) })
}

func (a *App) chooseCountry(code string) {
	s := a.lib.Settings()
	s.ChartCountry = code
	a.lib.SetSettings(s)
	a.save()
	a.loadCharts(code)
}

// chartList is the songs of one chart, asked for when its tab is first shown.
func (a *App) chartList(item ytm.Item) *loaded[ytm.Page] {
	l := a.charts.lists[item.BrowseID]
	if l == nil {
		l = &loaded[ytm.Page]{}
		a.charts.lists[item.BrowseID] = l
		a.loadChartList(l, item)
	}
	return l
}

func (a *App) loadChartList(l *loaded[ytm.Page], item ytm.Item) {
	fetch(a, l, func(ctx context.Context) (ytm.Page, error) { return a.yt.Open(ctx, item.BrowseID) })
}

// pageTitle is the big heading of the chart and release pages, with a way
// back and room for one control.
func (a *App) pageTitle(c *ui.Context, s theme.Scheme, title string, extra func()) {
	ui.Row(c.Key("page-title")).Height(76 - (titleStrip(c)-sheetMargin)/2).Shrink(0).PaddingLeft(pagePad - 8).PaddingRight(pagePad).
		Gap(14).AlignItems(ui.Center).DragWindow().Children(func() {
		if iconButton(c, "back", "Back", icons.CaretLeft, 40, s.OnSurface, s.SurfaceHigh).Clicked() {
			a.navigate(a.cameFrom)
		}
		poster(c, title, 34, s.OnSurface)
		ui.Box(c).Grow(1)
		if extra != nil {
			extra()
		}
	})
}

func (a *App) chartsView(c *ui.Context, s theme.Scheme) {
	data := &a.charts.data
	found := data.value
	a.pageTitle(c, s, "Muse Charts", func() {
		if len(found.Countries) == 0 {
			return
		}
		b := button(c, "country", found.Country.Name, icons.CaretDown, s.SurfaceHighest, s.OnSurface)
		a.dropMenu(c, b, func(m *ui.Menu) {
			for _, country := range found.Countries {
				if m.Item(country.Name).Checked(country.Code == found.Country.Code).Chosen() {
					a.chooseCountry(country.Code)
				}
			}
		})
	})
	switch {
	case data.busy:
		a.waiting(c, s, 420)
		return
	case data.problem != "":
		a.failed(c, s, data.problem, func() { a.loadCharts(a.lib.Settings().ChartCountry) })
		return
	}
	ui.Row(c.Key("tabs")).Gap(8).Wrap().Padding(0, pagePad, 10, pagePad).Children(func() {
		for i, list := range found.Lists {
			name := ytm.ChartName(list.Title)
			if chip(c, s, "chart-"+list.BrowseID, name, a.charts.tab == i) {
				a.charts.tab, a.charts.list = i, &ui.ListState{}
			}
		}
		if len(found.Artists) > 0 && chip(c, s, "chart-artists", "Artists", a.charts.tab == len(found.Lists)) {
			a.charts.tab, a.charts.list = len(found.Lists), &ui.ListState{}
		}
	})
	if a.charts.tab >= len(found.Lists) {
		var lines []entry
		for i, artist := range found.Artists {
			lines = append(lines, entry{"artist" + itoa(i), func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					rank(c, s, artist.Rank, artist.Move)
					ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.itemRow(c, s, artist) })
				})
			}})
		}
		a.entries(c, "chart-artists", a.charts.list, lines)
		return
	}
	chosen := found.Lists[a.charts.tab]
	songsOf := a.chartList(chosen)
	switch {
	case songsOf.busy:
		a.waiting(c, s, 420)
		return
	case songsOf.problem != "":
		a.failed(c, s, songsOf.problem, func() { a.loadChartList(songsOf, chosen) })
		return
	}
	songs := songsOf.value.Songs()
	if len(songs) == 0 {
		note(c, s, "This chart is empty.")
		return
	}
	ids := a.songIDs(songs)
	lines := []entry{{"first", func() { a.firstOfChart(c, s, chosen, songs[0], ids) }}}
	for i := 1; i < len(ids); i++ {
		lines = append(lines, entry{"rank" + itoa(i) + songs[i].VideoID, func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				place := songs[i].Rank
				if place == 0 {
					place = i + 1
				}
				rank(c, s, place, songs[i].Move)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.songRow(c, s, ids, i) })
			})
		}})
	}
	a.entries(c, "chart-"+chosen.BrowseID, a.charts.list, lines)
}

// rank is a place on a chart and whether it rose or fell.
func rank(c *ui.Context, s theme.Scheme, place, move int) {
	ui.Column(c).Width(56).Shrink(0).Margin(0, 0, 0, pagePad-12).AlignItems(ui.Center).Children(func() {
		text(c, strconv.Itoa(place), 19, 800, s.OnSurface)
		switch move {
		case 1:
			ui.Icon(c, icons.CaretDown).FontSize(11).TextColor(leaf).Rotate(180).Label("Rose")
		case -1:
			ui.Icon(c, icons.CaretDown).FontSize(11).TextColor(rose).Label("Fell")
		}
	})
}

// firstOfChart is the number one, drawn large.
func (a *App) firstOfChart(c *ui.Context, s theme.Scheme, list, first ytm.Item, ids []int) {
	ui.Row(c).Margin(4, pagePad, 14, pagePad).Padding(22).Gap(24).AlignItems(ui.Center).Radius(theme.RadiusXXL).
		Background(s.SurfaceHigh).Children(func() {
		poster(c, "1", 110, tileLocal)
		a.cover(c, cardArt(first), 148, 148, theme.RadiusLarge, 320)
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Start).Children(func() {
			line(c, list.Title, 12, 800, s.OnSurfaceVariant)
			line(c, first.Title, 24, 800, s.OnSurface)
			line(c, first.Artist, 14, 600, s.OnSurfaceVariant)
			ui.Row(c).Gap(10).Padding(10, 0, 0, 0).Children(func() {
				if button(c, "chart-play", "Play chart", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() {
					a.playList(ids, 0)
				}
				if button(c, "chart-shuffle", "Shuffle", icons.Shuffle, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.playList(a.shuffled(ids), 0)
				}
			})
		})
	})
}

// ----- Fresh Drops -----

func (a *App) openDrops() {
	a.page, a.filter, a.pages = pageDrops, nil, nil
	a.needHome()
	if a.drops.list == nil {
		a.drops.list = &ui.ListState{}
	}
	if !a.drops.data.started || a.drops.data.problem != "" {
		a.loadDrops()
	}
}

func (a *App) loadDrops() {
	fetch(a, &a.drops.data, func(ctx context.Context) ([]ytm.Section, error) { return a.yt.NewReleases(ctx) })
	a.loadFollowed()
}

// topArtists are the online artists played most, a few of them.
func (a *App) topArtists() []ytm.Item {
	var out []ytm.Item
	seen := map[string]bool{}
	for _, id := range a.lists.top {
		t, ok := a.track(id)
		if ok && t.ArtistID != "" && !seen[t.ArtistID] {
			seen[t.ArtistID] = true
			name, _, _ := strings.Cut(t.Artist, ",")
			out = append(out, ytm.Item{Kind: ytm.Artist, BrowseID: t.ArtistID, Title: name})
		}
		if len(out) == 5 {
			break
		}
	}
	return out
}

// loadFollowed looks for this year's and last year's releases by the artists
// played most.
func (a *App) loadFollowed() {
	artists := a.topArtists()
	year := time.Now().Year()
	recent := []string{strconv.Itoa(year), strconv.Itoa(year - 1)}
	fetch(a, &a.drops.followed, func(ctx context.Context) ([]ytm.Section, error) {
		found := ytm.Section{Title: "From artists you play"}
		listed := map[string]bool{}
		for _, artist := range artists {
			page, err := a.yt.Open(ctx, artist.BrowseID)
			if err != nil {
				log.Printf("releases of %s: %v", artist.Title, err)
				continue
			}
			for _, section := range page.Sections {
				title := strings.ToLower(section.Title)
				kind := ""
				switch {
				case strings.HasPrefix(title, "single"):
					kind = "Single"
				case strings.HasPrefix(title, "album"):
					kind = "Album"
				default:
					continue
				}
				for _, item := range section.Items {
					key := artist.BrowseID + kind + strings.ToLower(item.Title)
					if !listed[key] && item.Kind == ytm.Album && slices.ContainsFunc(recent, func(y string) bool { return strings.Contains(item.Subtitle, y) }) {
						listed[key] = true
						when := item.Subtitle[max(0, len(item.Subtitle)-4):]
						item.Subtitle = kind + " · " + artist.Title + " · " + when
						found.Items = append(found.Items, item)
					}
				}
			}
		}
		if len(found.Items) == 0 {
			return nil, nil
		}
		return []ytm.Section{found}, nil
	})
}

// releases gathers what is new: from artists you play, then the albums the
// home shows as new, then what the release pages hold.
func (a *App) releases() []ytm.Section {
	out := slices.Clone(a.drops.followed.value)
	for _, section := range a.feed.value.Sections {
		if strings.Contains(strings.ToLower(section.Title), "new release") {
			out = append(out, section)
		}
	}
	out = append(out, a.drops.data.value...)
	if a.drops.kind == 0 {
		return out
	}
	prefixes := [][]string{nil, {"Single", "EP"}, {"Album"}}[a.drops.kind]
	var narrowed []ytm.Section
	for _, section := range out {
		kept := ytm.Section{Title: section.Title}
		for _, item := range section.Items {
			if item.Kind == ytm.Album && slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(item.Subtitle, p) }) {
				kept.Items = append(kept.Items, item)
			}
		}
		if len(kept.Items) > 0 {
			narrowed = append(narrowed, kept)
		}
	}
	return narrowed
}

func (a *App) dropsView(c *ui.Context, s theme.Scheme) {
	a.pageTitle(c, s, "Fresh Drops", nil)
	ui.Row(c.Key("kinds")).Gap(8).Padding(0, pagePad, 10, pagePad).Children(func() {
		for i, name := range []string{"Everything", "Singles", "Albums"} {
			if chip(c, s, "kind-"+name, name, a.drops.kind == i) {
				a.drops.kind, a.drops.list = i, &ui.ListState{}
			}
		}
	})
	sections := a.releases()
	busy := a.drops.data.busy || a.feed.busy
	var lines []entry
	for n, section := range sections {
		lines = append(lines, entry{"drop" + itoa(n) + section.Title, func() {
			ui.Box(c).PaddingY(8).Children(func() { a.webShelf(c, s, "drop"+itoa(a.drops.kind)+"-"+itoa(n), section) })
		}})
	}
	switch {
	case busy:
		lines = append(lines, entry{"waiting", func() { a.waiting(c, s, 260) }})
	case len(lines) == 0 && a.drops.data.problem != "":
		a.failed(c, s, a.drops.data.problem, a.loadDrops)
		return
	case len(lines) == 0:
		note(c, s, "Nothing new here just now.")
		return
	}
	a.entries(c, "drops", a.drops.list, lines)
}

// featureCard is one of the two large doors on the search page.
func featureCard(c *ui.Context, key, title, subtitle, from, to string, icon *ui.SVG) bool {
	card := ui.ButtonBase(c.Key(key)).Row().Grow(1).Basis(0).MinWidth(240).Height(118).Padding(20).Gap(14).
		AlignItems(ui.Center).Radius(theme.RadiusXL).Clip().Cursor(ui.CursorPointer).Label(title)
	card.Gradient(ui.Hex(from), ui.Hex(to), 120)
	lift := card.Spring("lift", boolTo(card.Hovered() || card.FocusWithin()), ui.SpringOptions{Duration: 320 * time.Millisecond})
	card.Translate(0, -3*lift)
	card.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Start).Children(func() {
			poster(c, title, 28, white)
			line(c, subtitle, 13, 600, white.Alpha(0.86))
		})
		ui.Icon(c, icon).FontSize(46).TextColor(white.Alpha(0.6))
	})
	return card.Clicked()
}
