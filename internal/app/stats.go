package app

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

type statsState struct {
	history bool // the History tab, else Stats
	period  int
	list    *ui.ListState

	// Counting years of plays takes too long to do for every frame, so the
	// results are kept until what they came from changes.
	sum struct {
		revision, generation, period int
		made                         time.Time
		found                        summary
	}
	rows struct {
		revision, generation int
		day                  string
		list                 []historyRow
	}
}

// historyRow is a heading, or a play with its time.
type historyRow struct {
	heading, at string
	play, track int
}

var periods = []struct {
	name string
	days int // zero for all time
}{{"7 days", 7}, {"30 days", 30}, {"This year", -1}, {"All time", 0}}

// counted is a song, artist or album with how often it was played.
type counted struct {
	name  string
	id    int // a track that stands for it
	plays int
}

type summary struct {
	plays                  int
	minutes                float64
	artistCount, songCount int
	songs, artists, albums []counted
}

// summarise counts the plays since a time. A zero since counts everything.
func (a *App) summarise(history []library.Play, since time.Time) summary {
	var out summary
	perSong := map[int]int{}
	var order []int // as first heard, so that ties do not move about
	for _, p := range history {
		if p.At.Before(since) {
			continue
		}
		if _, ok := a.byID[p.Track]; !ok {
			continue
		}
		if perSong[p.Track] == 0 {
			order = append(order, p.Track)
		}
		perSong[p.Track]++
		out.plays++
		out.minutes += p.Seconds / 60
	}
	artistsBy, albumsBy := map[string]*counted{}, map[string]*counted{}
	count := func(into map[string]*counted, key, name string, id, plays int) {
		if name == "" {
			return
		}
		c := into[key]
		if c == nil {
			c = &counted{name: name, id: id}
			into[key] = c
		}
		c.plays += plays
	}
	songs := make([]counted, 0, len(order))
	for _, id := range order {
		t := &a.tracks[a.byID[id]]
		n := perSong[id]
		songs = append(songs, counted{name: t.Title, id: id, plays: n})
		first, _, _ := strings.Cut(t.Artist, ",")
		count(artistsBy, strings.ToLower(first), first, id, n)
		if t.Album != "" {
			count(albumsBy, strings.ToLower(t.Album+"\x00"+first), t.Album, id, n)
		}
	}
	top := func(all []counted) []counted {
		slices.SortStableFunc(all, func(x, y counted) int { return cmp.Compare(y.plays, x.plays) })
		return all[:min(5, len(all))]
	}
	of := func(from map[string]*counted) []counted {
		var all []counted
		for _, key := range slices.Sorted(maps.Keys(from)) {
			all = append(all, *from[key])
		}
		return top(all)
	}
	out.songCount, out.artistCount = len(songs), len(artistsBy)
	out.songs, out.artists, out.albums = top(songs), of(artistsBy), of(albumsBy)
	return out
}

// stats is the summary for the chosen period, counted again only when the
// plays or the songs changed; time listened is brought up to date every few
// seconds.
func (a *App) periodSummary(now time.Time) summary {
	_, revision := a.lib.HistoryInfo()
	c := &a.stats.sum
	if c.made.IsZero() || c.revision != revision || c.generation != a.generation || c.period != a.stats.period || now.Sub(c.made) > 5*time.Second {
		c.revision, c.generation, c.period, c.made = revision, a.generation, a.stats.period, now
		c.found = a.summarise(a.lib.History(), since(a.stats.period, now))
	}
	return c.found
}

func since(period int, now time.Time) time.Time {
	switch days := periods[period].days; {
	case days > 0:
		return now.AddDate(0, 0, -days)
	case days < 0:
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
	}
	return time.Time{}
}

func (a *App) openStats(history bool) {
	a.page, a.filter, a.pages = pageStats, nil, nil
	a.stats.history, a.stats.list = history, &ui.ListState{}
}

func plays(n int) string {
	if n == 1 {
		return "1 play"
	}
	return itoa(n) + " plays"
}

// day names a date as a history heading.
func day(at, now time.Time) string {
	y, m, d := at.Date()
	same := func(t time.Time) bool {
		ty, tm, td := t.Date()
		return ty == y && tm == m && td == d
	}
	switch {
	case same(now):
		return "Today"
	case same(now.AddDate(0, 0, -1)):
		return "Yesterday"
	}
	return at.Format("Monday, 2 January 2006")
}

func (a *App) statsView(c *ui.Context, s theme.Scheme) {
	a.pageTitle(c, s, "Your listening", func() {
		if n, _ := a.lib.HistoryInfo(); a.stats.history && n > 0 {
			if button(c, "clear-history", "Clear history", nil, ui.Transparent, s.OnSurface).Clicked() {
				a.ask("Clear history?", "Play counts, Top 50, Recent and these stats start empty again. This cannot be undone.", "Clear", "", false, func(string) {
					a.lib.ClearHistory()
					a.changed()
				})
			}
		}
	})
	ui.Row(c.Key("stat-tabs")).Gap(8).Padding(0, pagePad, 10, pagePad).Children(func() {
		if chip(c, s, "tab-stats", "Stats", !a.stats.history) {
			a.stats.history, a.stats.list = false, &ui.ListState{}
		}
		if chip(c, s, "tab-history", "History", a.stats.history) {
			a.stats.history, a.stats.list = true, &ui.ListState{}
		}
	})
	wrapped := a.wrappedAccess()
	offer := func() {
		ui.Row(c).Padding(0, pagePad, 14, pagePad).Children(func() {
			if featureCard(c, "card-replay", "Wrapped", "Your year as a night sky", "#3a2a8c", "#8c3a6b", icons.MoonStars) {
				a.openReplay()
			}
		})
	}
	if n, _ := a.lib.HistoryInfo(); n == 0 {
		// Someone new and signed in has the account's year to see.
		if wrapped.open && wrapped.signedIn {
			offer()
		}
		note(c, s, "Play something and your listening shows up here.")
		return
	}
	if a.stats.history {
		a.historyList(c, s)
		return
	}
	found := a.periodSummary(time.Now())
	lines := []entry{
		{"periods", func() {
			ui.Row(c.Key("periods")).Gap(6).Padding(0, pagePad, 14, pagePad).Children(func() {
				for i, p := range periods {
					if smallChip(c, s, "period-"+p.name, p.name, a.stats.period == i) {
						a.stats.period = i
					}
				}
			})
		}},
		{"totals", func() {
			ui.Row(c).Gap(12).Padding(0, pagePad, 6, pagePad).Children(func() {
				total := func(value, label string, fill, ink ui.Color) {
					ui.Column(c.Key(label)).Grow(1).Basis(0).Padding(18, 22, 18, 22).Gap(2).AlignItems(ui.Start).
						Radius(theme.RadiusXL).Background(fill).Children(func() {
						poster(c, value, 52, ink)
						line(c, label, 13, 700, ink.Alpha(0.9))
					})
				}
				total(itoa(int(found.minutes+0.5)), "minutes listened", tileLiked, white)
				total(itoa(found.songCount), "different songs", tileLocal, tileInk)
				total(itoa(found.artistCount), "artists", s.SurfaceHigh, s.OnSurface)
			})
		}},
	}
	if wrapped.open {
		lines = append([]entry{{"replay", offer}}, lines...)
	}
	ranked := func(title string, list []counted, label func(counted) (string, string), open func(counted)) {
		if len(list) == 0 {
			return
		}
		lines = append(lines, entry{title, func() { heading(c, s, title) }})
		for i, item := range list {
			lines = append(lines, entry{title + itoa(i), func() {
				t, ok := a.track(item.id)
				if !ok {
					return
				}
				name, detail := label(item)
				row := ui.ButtonBase(c.Key("ranked")).Row().Height(60).Gap(14).Padding(0, 12, 0, 12).Margin(0, pagePad-12).
					AlignItems(ui.Center).Radius(theme.RadiusMedium).Cursor(ui.CursorPointer).Label(title + ": " + name)
				row.Background(state(row, ui.Transparent, s.OnSurface))
				row.Children(func() {
					text(c, itoa(i+1), 18, 800, s.OnSurfaceVariant).Width(24)
					a.cover(c, t, 46, 46, theme.RadiusSmall, 128)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
						line(c, name, 14, 700, s.OnSurface)
						line(c, detail, 12.5, 500, s.OnSurfaceVariant)
					})
					line(c, plays(item.plays), 12.5, 700, s.OnSurfaceVariant)
				})
				if row.Clicked() {
					open(item)
				}
			}})
		}
	}
	ranked("Top songs", found.songs, func(item counted) (string, string) {
		t, _ := a.track(item.id)
		return item.name, t.Artist
	}, func(item counted) { a.playFrom([]int{item.id}, item.id) })
	ranked("Top artists", found.artists, func(item counted) (string, string) { return item.name, "Artist" }, func(item counted) {
		if t, ok := a.track(item.id); ok {
			a.goToArtist(t)
		}
	})
	ranked("Top albums", found.albums, func(item counted) (string, string) {
		t, _ := a.track(item.id)
		return item.name, t.Artist
	}, func(item counted) {
		if t, ok := a.track(item.id); ok {
			a.goToAlbum(t)
		}
	})
	a.entries(c, "stats", a.stats.list, lines)
}

// historyRows lists the plays, newest first, under the day of each.
func (a *App) historyRows(now time.Time) []historyRow {
	_, revision := a.lib.HistoryInfo()
	c, today := &a.stats.rows, now.Format("2006-01-02")
	if c.list != nil && c.revision == revision && c.generation == a.generation && c.day == today {
		return c.list
	}
	c.revision, c.generation, c.day, c.list = revision, a.generation, today, []historyRow{}
	history := a.lib.History()
	last := ""
	for i := len(history) - 1; i >= 0 && len(c.list) < 1500; i-- {
		p := history[i]
		if _, ok := a.byID[p.Track]; !ok {
			continue
		}
		if date := p.At.Format("2006-01-02"); date != last {
			last = date
			c.list = append(c.list, historyRow{heading: day(p.At, now), play: i})
		}
		c.list = append(c.list, historyRow{at: p.At.Format("15:04"), play: i, track: p.Track})
	}
	return c.list
}

// historyList is everything played, newest first, under the day it was.
func (a *App) historyList(c *ui.Context, s theme.Scheme) {
	rows := a.historyRows(time.Now())
	lines := make([]entry, 0, len(rows)+1)
	for _, row := range rows {
		if row.heading != "" {
			lines = append(lines, entry{"day" + row.heading, func() { heading(c, s, row.heading) }})
			continue
		}
		lines = append(lines, entry{"play" + itoa(row.play), func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				line(c, row.at, 12, 600, s.OnSurfaceVariant).Width(44).Margin(0, 0, 0, pagePad).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.songRow(c, s, []int{row.track}, 0) })
			})
		}})
	}
	a.entries(c, "history", a.stats.list, lines)
}

// exportBackup saves a copy of the library where the user chooses.
func (a *App) exportBackup() {
	win := a.win
	a.run(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "Back up your library",
			DefaultPath: "museflow-backup-" + time.Now().Format("2006-01-02") + ".json",
			Filters:     []mygo.FileFilter{{Name: "MuseFlow backup", Extensions: []string{"json"}}}})
		if err != nil || path == "" {
			return
		}
		err = a.lib.Export(path)
		a.update(func() {
			if err != nil {
				a.say("Could not back up: " + err.Error())
			} else {
				a.say("Backup saved")
			}
		})
	})
}

func (a *App) restoreBackup(path string) {
	if a.scan != nil {
		a.say("Wait for the scan to finish")
		return
	}
	a.player.Stop()
	a.cancelLoad()
	if err := a.lib.Restore(path); err != nil {
		a.say("Could not restore: " + err.Error())
		return
	}
	a.queue, a.index, a.current, a.resume, a.filter = nil, 0, 0, 0, nil
	a.slots, a.before, a.undo = nil, nil, nil
	a.queueSeq++
	a.lyricsNow.id = 0
	a.volume = a.lib.Settings().Volume
	a.player.SetVolume(a.volume)
	a.player.SetSound(a.sound())
	a.refresh()
	a.restore()
	a.watchFolders()
	a.scanFolders(true)
	a.applyPhone()
	a.say("Library restored")
}
