package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

// The Android app's on-device mixes (OnDeviceMixGenerator), made from what was
// played here: one for the time of day and up to three daily ones.

type mixCache struct {
	generation, hour int
	day              int
	mixes            []group
}

// daylistFor names the part of the day an hour is in, and tells whether
// another hour is in the same part.
func daylistFor(hour int) (name string, holds func(int) bool) {
	between := func(from, to int) func(int) bool {
		return func(h int) bool { return h >= from && h <= to }
	}
	switch {
	case hour >= 5 && hour <= 9:
		return "Early Morning Glow", between(5, 9)
	case hour >= 10 && hour <= 15:
		return "Midday Focus Flow", between(10, 15)
	case hour >= 16 && hour <= 20:
		return "Golden Hour Drift", between(16, 20)
	}
	return "Late Night Velvet", func(h int) bool { return h >= 21 || h <= 4 }
}

func headArtist(artist string) string {
	first, _, _ := strings.Cut(artist, ",")
	first, _, _ = strings.Cut(first, "&")
	return strings.TrimSpace(first)
}

func mixesOf(tracks []library.Track, history []library.Play, now time.Time) []group {
	byID := make(map[int]library.Track, len(tracks))
	for _, t := range tracks {
		byID[t.ID] = t
	}
	var out []group

	// What is usually played at this time of day comes first.
	name, holds := daylistFor(now.Hour())
	then := map[int]int{}
	for _, p := range history {
		if holds(p.At.In(now.Location()).Hour()) {
			then[p.Track]++
		}
	}
	var heard []library.Track
	for _, t := range tracks {
		if t.Plays > 0 {
			heard = append(heard, t)
		}
	}
	slices.SortStableFunc(heard, func(x, y library.Track) int {
		return cmp.Or(cmp.Compare(then[y.ID]*10+y.Plays, then[x.ID]*10+x.Plays), cmp.Compare(x.ID, y.ID))
	})
	if len(heard) >= 3 {
		day := group{name: name}
		var artists []string
		for _, t := range heard[:min(20, len(heard))] {
			day.ids = append(day.ids, t.ID)
			if len(artists) < 2 && !slices.Contains(artists, t.Artist) {
				artists = append(artists, t.Artist)
			}
		}
		day.detail = "For this hour · " + strings.Join(artists, " & ")
		out = append(out, day)
	}

	// Daily mixes gather the artists played or liked most.
	type artist struct {
		name  string
		songs []int
		plays int
	}
	found := map[string]*artist{}
	for _, t := range tracks {
		if t.Plays == 0 && !t.Liked {
			continue
		}
		head := headArtist(t.Artist)
		key := strings.ToLower(head)
		if key == "" || key == "unknown artist" {
			continue
		}
		a := found[key]
		if a == nil {
			a = &artist{name: head}
			found[key] = a
		}
		a.songs = append(a.songs, t.ID)
		a.plays += t.Plays
	}
	var ranked []*artist
	total := 0
	for _, a := range found {
		ranked = append(ranked, a)
		total += len(a.songs)
	}
	if total < 4 {
		return out
	}
	slices.SortFunc(ranked, func(x, y *artist) int {
		return cmp.Or(cmp.Compare(len(y.songs), len(x.songs)), cmp.Compare(y.plays, x.plays), cmp.Compare(x.name, y.name))
	})
	count := min(3, max(1, len(ranked)/2))
	for i := range count {
		mix := group{name: "Daily Mix " + itoa(i+1)}
		anchors := 0
		for j := i; j < len(ranked) && anchors < 3; j += count {
			if anchors == 0 {
				mix.detail = ranked[j].name + " & similar picks"
			}
			mix.ids = append(mix.ids, ranked[j].songs...)
			anchors++
		}
		mix.ids = mix.ids[:min(18, len(mix.ids))]
		if len(mix.ids) >= 2 {
			// The order changes each day.
			seed := uint64(now.YearDay()*31 + i)
			for k := len(mix.ids) - 1; k > 0; k-- {
				seed = seed*6364136223846793005 + 1442695040888963407
				n := int((seed >> 33) % uint64(k+1))
				mix.ids[k], mix.ids[n] = mix.ids[n], mix.ids[k]
			}
			out = append(out, mix)
		}
	}
	return out
}

// mixes are rebuilt when the library changes or the hour turns, not while the
// song that was just started reorders them under the pointer.
func (a *App) mixes(now time.Time) []group {
	m := &a.mixed
	if m.mixes == nil || m.hour != now.Hour() || m.day != now.YearDay() {
		m.hour, m.day = now.Hour(), now.YearDay()
		m.mixes = mixesOf(a.tracks, a.lib.History(), now)
		if m.mixes == nil {
			m.mixes = []group{}
		}
	}
	return m.mixes
}

func (a *App) mixShelf(c *ui.Context, s theme.Scheme) {
	mixes := a.mixes(time.Now())
	if len(mixes) == 0 {
		return
	}
	a.shelf(c, s, "mixes", "Mixes for you", len(mixes), func(i int) {
		g := mixes[i]
		open, play := a.card(c, s, "mix-"+g.name, g.name, g.detail, a.cover1(g), 172, false, a.mixMenu(c, g), a.mosaic(c, g.ids, 172))
		switch {
		case play:
			a.playList(g.ids, 0)
		case open:
			a.open("Mix", g)
		}
	})
}

// mosaic lays the first four different covers of a list over its card, as the
// Android app's playlist covers are.
func (a *App) mosaic(c *ui.Context, ids []int, size float32) func() {
	var four []library.Track
	seen := map[string]bool{}
	for _, id := range ids {
		t, ok := a.track(id)
		if !ok || len(four) == 4 {
			continue
		}
		key := t.Art + "\x00" + t.Album + "\x00" + t.Artist
		if !seen[key] {
			seen[key] = true
			four = append(four, t)
		}
	}
	if len(four) < 4 {
		return func() {}
	}
	return func() {
		half := size / 2
		for i, t := range four {
			ui.Box(c.Key("mosaic-"+itoa(i))).Absolute().Left(float32(i%2)*half).Top(float32(i/2)*half).Size(half, half).PassThrough().
				Children(func() { a.cover(c, t, half, half, 0, 128) })
		}
	}
}
