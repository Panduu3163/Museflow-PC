package app

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// onThisPC is the filter after the catalogue's own.
const onThisPC = 5

var searchFilterNames = append(append([]string{}, ytm.FilterNames...), "Your library")

// searchState is what the search page shows beyond the field itself.
type searchState struct {
	seen      string // the field's text when last drawn
	submitted string // the words searched online
	filter    int
	results   [onThisPC]loaded[[]ytm.Section]
	suggest   loaded[[]string]
	// list is a pointer so that starting over gives a new state. A row of the
	// list can start over while the list is still being drawn, and the one
	// being drawn must keep its own.
	list *ui.ListState
}

// submit searches YouTube Music for query.
func (a *App) submit(query string) {
	query = strings.TrimSpace(query)
	if query == "" || !a.web() {
		return
	}
	a.query, a.find.seen, a.find.submitted, a.find.filter = query, query, query, 0
	for i := range a.find.results {
		a.find.results[i] = loaded[[]ytm.Section]{ticket: a.find.results[i].ticket + 1}
	}
	a.find.list = &ui.ListState{}
	// "All" leads with the songs search, which has the official recordings;
	// the mixed answer often puts a fan's video first.
	a.searchFor(0)
	a.searchFor(int(ytm.Songs))
}

// arrange orders the mixed answer for "All": the best match when it is a real
// recording or a page, then songs, then artists, albums and playlists.
func arrange(mixed, songs []ytm.Section) []ytm.Section {
	var out []ytm.Section
	seen := map[string]bool{}
	add := func(title string, limit int, items []ytm.Item, keep func(ytm.Item) bool) {
		section := ytm.Section{Title: title}
		for _, item := range items {
			key := item.VideoID + item.BrowseID
			if len(section.Items) < limit && !seen[key] && keep(item) {
				seen[key] = true
				section.Items = append(section.Items, item)
			}
		}
		if len(section.Items) > 0 {
			out = append(out, section)
		}
	}
	every := func(ytm.Item) bool { return true }
	var rest []ytm.Item
	for i, section := range mixed {
		if i == 0 && section.Title == "Top result" && len(section.Items) > 0 {
			// A song with no album is a video.
			// What is not added here stays among the rest.
			add("Top result", 1, section.Items[:1], func(item ytm.Item) bool { return item.Kind != ytm.Song || item.Album != "" })
		}
		rest = append(rest, section.Items...)
	}
	for _, section := range songs {
		add("Songs", 6, section.Items, every)
	}
	for _, group := range []struct {
		title string
		kind  ytm.Kind
	}{{"Artists", ytm.Artist}, {"Albums", ytm.Album}, {"Playlists", ytm.Playlist}} {
		add(group.title, 5, rest, func(item ytm.Item) bool { return item.Kind == group.kind })
	}
	add("Videos and more", 6, rest, func(item ytm.Item) bool { return item.Kind == ytm.Song })
	return out
}

func (a *App) searchFor(filter int) {
	query := a.find.submitted
	fetch(a, &a.find.results[filter], func(ctx context.Context) ([]ytm.Section, error) {
		return a.yt.Search(ctx, query, ytm.Filter(filter))
	})
}

// typed asks for completions as the words change.
func (a *App) typed() {
	if a.query == a.find.seen {
		return
	}
	a.find.seen = a.query
	query := strings.TrimSpace(a.query)
	a.find.suggest.ticket++
	a.find.suggest.value = nil
	if a.web() && len([]rune(query)) >= 2 && query != a.find.submitted {
		fetch(a, &a.find.suggest, func(ctx context.Context) ([]string, error) { return a.yt.Suggestions(ctx, query) })
	}
}

// searchPage is the Android search: one large pill; completions and what is on
// this PC while typing; then filtered results.
func (a *App) searchPage(c *ui.Context, s theme.Scheme) {
	a.header(c, s, "Search", nil)
	bar := ui.Row(c.Key("search-bar")).Height(56).Shrink(0).Margin(0, pagePad, 14, pagePad).Padding(0, 10, 0, 22).
		Gap(14).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHigh)
	bar.Children(func() {
		ui.Icon(c, icons.MagnifyingGlass).FontSize(20).TextColor(s.OnSurfaceVariant)
		placeholder := "Artists, songs and more"
		if !a.web() {
			placeholder = "Search your music"
		}
		field := ui.TextInputBase(c.Key("search-field"), &a.query).Grow(1).MinWidth(0).
			FontSize(15.5).TextColor(s.OnSurface).Label("Search").Placeholder(placeholder)
		if a.focusSearch {
			field.Focus()
			a.focusSearch = false
		}
		if field.Submitted() {
			if a.web() {
				a.submit(a.query)
			} else {
				a.playList(a.results(), 0)
			}
		}
		if a.query != "" && iconButton(c, "clear-search", "Clear search", icons.X, 38, s.OnSurfaceVariant, ui.Transparent).Clicked() {
			a.query = ""
		}
	})
	a.typed()

	query := strings.TrimSpace(a.query)
	// Each of the three eases in as it takes over.
	shows, key := a.whileTyping, "typing"
	switch {
	case query == "":
		shows, key = func(c *ui.Context, s theme.Scheme, _ string) { a.searchLanding(c, s) }, "landing"
	case a.web() && query == a.find.submitted:
		shows, key = func(c *ui.Context, s theme.Scheme, _ string) { a.searchResults(c, s) }, "results-"+query
	}
	a.easeIn(c, "search-"+key).Grow(1).MinHeight(0).Children(func() { shows(c, s, query) })
}

func (a *App) localLines(c *ui.Context, s theme.Scheme, limit int) []entry {
	ids := a.results()
	if limit > 0 {
		ids = ids[:min(limit, len(ids))]
	}
	var lines []entry
	for i := range ids {
		lines = append(lines, entry{"local" + itoa(ids[i]), func() { a.songRow(c, s, ids, i) }})
	}
	return lines
}

func note(c *ui.Context, s theme.Scheme, message string) {
	text(c, message, 14, 500, s.OnSurfaceVariant).Padding(8, pagePad, 8, pagePad)
}

func (a *App) whileTyping(c *ui.Context, s theme.Scheme, query string) {
	var lines []entry
	if a.web() {
		completions := append([]string{query}, a.find.suggest.value...)
		seen := map[string]bool{}
		for _, word := range completions {
			if seen[strings.ToLower(word)] {
				continue
			}
			seen[strings.ToLower(word)] = true
			lines = append(lines, entry{"suggest-" + word, func() {
				row := ui.ButtonBase(c.Key("suggestion")).Row().Height(44).Gap(14).Padding(0, 14, 0, 14).Margin(0, pagePad-6).
					AlignItems(ui.Center).Radius(theme.RadiusMedium).Cursor(ui.CursorPointer).Label("Search for " + word)
				row.Background(state(row, ui.Transparent, s.OnSurface))
				row.Children(func() {
					ui.Icon(c, icons.MagnifyingGlass).FontSize(16).TextColor(s.OnSurfaceVariant)
					line(c, word, 14.5, 600, s.OnSurface).Grow(1)
				})
				if row.Clicked() {
					a.submit(word)
				}
			}})
		}
	}
	local := a.localLines(c, s, 0)
	if len(local) > 0 {
		lines = append(lines, entry{"local-head", func() { heading(c, s, "In your library") }})
		lines = append(lines, local...)
	} else if !a.web() {
		note(c, s, "No matches for “"+query+"”.")
		return
	}
	a.entries(c, "typing", a.find.list, lines)
}

func (a *App) searchResults(c *ui.Context, s theme.Scheme) {
	ui.Row(c.Key("filters")).Gap(8).Wrap().Padding(0, pagePad, 8, pagePad).Children(func() {
		for i, name := range searchFilterNames {
			if chip(c, s, "filter-"+name, name, a.find.filter == i) {
				a.find.filter = i
				a.find.list = &ui.ListState{}
				if i < onThisPC && !a.find.results[i].started {
					a.searchFor(i)
				}
			}
		}
	})
	filter := a.find.filter
	if filter == onThisPC {
		if len(a.results()) == 0 {
			note(c, s, "Nothing in your library matches.")
			return
		}
		a.entries(c, "on-pc", a.find.list, a.localLines(c, s, 0))
		return
	}
	found := &a.find.results[filter]
	busy, shown := found.busy, found.value
	if filter == 0 {
		songs := &a.find.results[ytm.Songs]
		busy = busy || songs.busy
		shown = arrange(found.value, songs.value)
	}
	var lines []entry
	if filter == 0 {
		if local := a.localLines(c, s, 3); len(local) > 0 {
			lines = append(lines, entry{"local-head", func() { heading(c, s, "In your library") }})
			lines = append(lines, local...)
		}
	}
	switch {
	case busy:
		lines = append(lines, entry{"waiting", func() { a.waiting(c, s, 420) }})
	case found.problem != "":
		lines = append(lines, entry{"failed", func() { a.failed(c, s, found.problem, func() { a.searchFor(filter) }) }})
	case len(found.value) == 0:
		lines = append(lines, entry{"none", func() { note(c, s, "No matches for “"+a.find.submitted+"”.") }})
	}
	if !busy {
		for n, section := range shown {
			title := section.Title
			if title == "" {
				title = "Results"
			}
			lines = append(lines, entry{"h" + itoa(n), func() { heading(c, s, title) }})
			for i, item := range section.Items {
				key := itoa(n) + "-" + itoa(i) + item.VideoID + item.BrowseID
				if item.Kind == ytm.Song {
					lines = append(lines, entry{key, func() {
						// A song chosen from a search plays by itself; similar
						// ones follow it.
						id := a.songID(item)
						a.songRow(c, s, []int{id}, 0)
					}})
				} else {
					lines = append(lines, entry{key, func() { a.itemRow(c, s, item) }})
				}
			}
		}
	}
	a.entries(c, "results-"+itoa(filter), a.find.list, lines)
}

// searchLanding offers the moods of the day and the artists on this PC.
func (a *App) searchLanding(c *ui.Context, s theme.Scheme) {
	a.needHome()
	moods := a.feed.value.Chips
	artists := a.lists.artists
	if len(artists) == 0 && !a.web() {
		note(c, s, "Type to find music.")
		return
	}
	ui.Scroll(c.Key("search-landing")).TrackScroll(a.scrollFor(pageSearch)).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Gap(12).Padding(6, pagePad, a.clearance(), pagePad).Children(func() {
			if a.web() {
				_, wide := cardColumns(c, 440, 14)
				ui.Row(c.Key("features")).Gap(14).Wrap().Children(func() {
					if a.categoryCard(c, "card-charts", "Muse Charts", "What is charting now", wide, 132) {
						a.openCharts()
					}
					if a.categoryCard(c, "card-fresh", "Fresh Drops", "New singles and albums", wide, 132) {
						a.openDrops()
					}
				})
			}
			if a.web() && len(moods) > 0 {
				line(c, "Moods", 21, 800, s.OnSurface)
				_, wide := cardColumns(c, 236, 14)
				ui.Row(c.Key("moods")).Gap(14).Wrap().Children(func() {
					for i, m := range moods {
						if a.categoryCard(c, "mood-"+m.Title, m.Title, "", wide, 118) {
							a.navigate(pageHome)
							a.chooseMood(i + 1)
						}
					}
				})
			}
			if len(artists) > 0 {
				line(c, "Your artists", 21, 800, s.OnSurface).Padding(8, 0, 0, 0)
				_, wide := cardColumns(c, 204, 14)
				ui.Row(c.Key("artists")).Gap(14).Wrap().Children(func() {
					for _, g := range artists[:min(24, len(artists))] {
						t, ok := a.track(g.ids[0])
						if !ok {
							continue
						}
						tile := ui.ButtonBase(c.Key("artist-"+g.name)).Size(wide, 124).Radius(theme.RadiusLarge).Clip().
							Cursor(ui.CursorPointer).Label(g.name)
						tile.Children(func() {
							a.cover(c, t, wide, 124, theme.RadiusLarge, 320)
							ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
								Gradient(black.Alpha(0.05), black.Alpha(0.75), 180)
							line(c, g.name, 17, 800, white).Absolute().Left(14).Right(14).Bottom(12).PassThrough()
						})
						if tile.Clicked() {
							a.open("Artist", g)
						}
					}
				})
			}
		})
	})
}
