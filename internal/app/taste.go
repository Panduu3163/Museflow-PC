package app

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

// What the listener likes, worked out from what they liked and played here or
// brought from the phone and their accounts. Home is made from it, so it
// changes when an import, a restore or a sign-in adds to the library.

type favouriteArtist struct {
	name string
	// id is the artist's page online, "" when only files are known.
	id string
	// track is one of their songs, for a picture.
	track int
	songs []int
	plays int
	score int
}

type taste struct {
	// artists are the favourites, the most loved first.
	artists []favouriteArtist
	// favourites are liked and often played songs, in an order that changes
	// daily.
	favourites []int
	onRepeat   []int
	rediscover []int

	// The last seven days.
	weekMinutes float64
	weekPlays   int
	weekSongs   int
	weekArtist  string
}

const (
	repeatDays = 14
	recentDays = 30
)

// daily shuffles ids in an order that holds for one day. Each id has its own
// place in it, so that liking or unliking one song leaves the others where they
// were; Home's covers must not change under the listener's hand.
func daily(ids []int, day, salt int) []int {
	seed := uint64(day*1009+salt+1) * 0x9e3779b97f4a7c15
	place := func(id int) uint64 { // the splitmix64 mixer
		x := uint64(id) + seed
		x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
		x = (x ^ x>>27) * 0x94d049bb133111eb
		return x ^ x>>31
	}
	out := slices.Clone(ids)
	slices.SortStableFunc(out, func(x, y int) int { return cmp.Compare(place(x), place(y)) })
	return out
}

func tasteOf(tracks []library.Track, history []library.Play, now time.Time) taste {
	var out taste
	byID := make(map[int]library.Track, len(tracks))
	for _, t := range tracks {
		byID[t.ID] = t
	}
	day := now.Year()*400 + now.YearDay()

	lately := map[int]int{} // plays of each song in the repeat window
	month := map[int]int{}
	weekSongs := map[int]bool{}
	weekArtists := map[string]int{}
	for _, p := range history {
		t, ok := byID[p.Track]
		if !ok {
			continue
		}
		age := now.Sub(p.At)
		if age <= repeatDays*24*time.Hour {
			lately[p.Track]++
		}
		if age <= recentDays*24*time.Hour {
			month[p.Track]++
		}
		if age <= 7*24*time.Hour {
			out.weekPlays++
			out.weekMinutes += p.Seconds / 60
			weekSongs[p.Track] = true
			weekArtists[headArtist(t.Artist)]++
		}
	}
	out.weekSongs = len(weekSongs)
	for name, n := range weekArtists {
		best := weekArtists[out.weekArtist]
		if name != "" && name != "Unknown artist" && (n > best || n == best && name < out.weekArtist) {
			out.weekArtist = name
		}
	}

	found := map[string]*favouriteArtist{}
	var favourites, forgotten []int
	for _, t := range tracks {
		if !t.Liked && t.Plays == 0 {
			continue
		}
		if t.Liked || t.Plays >= 2 {
			favourites = append(favourites, t.ID)
			if now.Sub(t.LastPlayed) > repeatDays*24*time.Hour {
				forgotten = append(forgotten, t.ID)
			}
		}
		head := headArtist(t.Artist)
		if head == "" || head == "Unknown artist" {
			continue
		}
		key := strings.ToLower(head)
		a := found[key]
		if a == nil {
			a = &favouriteArtist{name: head, track: t.ID}
			found[key] = a
		}
		// The page of the first singer named is the one the id belongs to.
		if a.id == "" && t.ArtistID != "" {
			a.id, a.track = t.ArtistID, t.ID
		}
		a.songs = append(a.songs, t.ID)
		a.plays += t.Plays
		a.score += t.Plays + 3*month[t.ID]
		if t.Liked {
			a.score += 2
		}
	}
	for _, a := range found {
		out.artists = append(out.artists, *a)
	}
	slices.SortFunc(out.artists, func(x, y favouriteArtist) int {
		return cmp.Or(cmp.Compare(y.score, x.score), cmp.Compare(x.name, y.name))
	})
	out.artists = out.artists[:min(20, len(out.artists))]

	out.favourites = daily(favourites, day, 1)
	out.rediscover = daily(forgotten, day, 2)
	out.rediscover = out.rediscover[:min(20, len(out.rediscover))]

	for id, n := range lately {
		if n >= 2 {
			out.onRepeat = append(out.onRepeat, id)
		}
	}
	slices.SortFunc(out.onRepeat, func(x, y int) int {
		return cmp.Or(cmp.Compare(lately[y], lately[x]), cmp.Compare(byID[y].Plays, byID[x].Plays), cmp.Compare(x, y))
	})
	out.onRepeat = out.onRepeat[:min(24, len(out.onRepeat))]
	return out
}

type personal struct {
	generation, day int
	taste           taste
	// featured are the songs of Home's large covers.
	featured []int

	// The online rows made from the taste, and what they were made from.
	signature string
	picks     loaded[[]ytm.Item]
	radar     loaded[[]ytm.Item]
	more      []*artistRow
}

type artistRow struct {
	name  string
	songs loaded[[]ytm.Item]
}

// taste is worked out again when the library changes or a new day starts, not
// as each song starts.
func (a *App) tasteNow() *taste {
	p := &a.home_
	now := time.Now()
	if p.generation != a.generation || p.day != now.YearDay() {
		p.generation, p.day = a.generation, now.YearDay()
		p.taste = tasteOf(a.tracks, a.lib.History(), now)
		p.featured = featuredOf(p.taste.favourites, a.lists.all, a.home_.day)
	}
	return &p.taste
}

// featuredCount is how many songs take turns in Home's large covers: enough
// to fill the widest screen many times over.
const featuredCount = 36

// featuredOf picks them: favourites first, then others of the listener's songs,
// in an order that changes daily.
func featuredOf(favourites, all []int, day int) []int {
	out := slices.Clone(favourites[:min(featuredCount, len(favourites))])
	if len(out) >= featuredCount {
		return out
	}
	have := map[int]bool{}
	for _, id := range out {
		have[id] = true
	}
	for _, id := range daily(all, day, 7) {
		if len(out) >= featuredCount {
			break
		}
		if !have[id] {
			out = append(out, id)
		}
	}
	return out
}

// loadPersonal asks for the online rows that follow the listener's taste.
// They are asked for again when the taste changes much, not on every like.
func (a *App) loadPersonal() {
	if !a.web() {
		return
	}
	found := a.tasteNow()
	var names []string
	for _, artist := range found.artists[:min(3, len(found.artists))] {
		names = append(names, artist.name)
	}
	// The first few online favourites count one by one, as each gives a new
	// song to start from.
	online := 0
	for _, id := range found.favourites {
		if t, ok := a.track(id); ok && t.Video != "" {
			online++
		}
	}
	signature := itoa(a.home_.day) + "|" + strings.Join(names, "|") + "|" + itoa(min(online, 3)) + "|" + itoa(online/25) +
		"|" + itoa(min(len(a.lists.followed), 8))
	if signature == a.home_.signature {
		return
	}
	a.home_.signature = signature

	// New songs like a few of the favourites.
	var seeds []string
	have := map[string]bool{}
	for _, t := range a.tracks {
		if t.Video != "" {
			have[t.Video] = true
		}
	}
	for _, id := range found.favourites {
		if t, ok := a.track(id); ok && t.Video != "" && len(seeds) < 3 {
			seeds = append(seeds, t.Video)
		}
	}
	// What is shown stays until its successor arrives.
	a.home_.picks = loaded[[]ytm.Item]{ticket: a.home_.picks.ticket, value: a.home_.picks.value}
	if len(seeds) == 0 {
		a.home_.picks.value = nil
	} else {
		fetch(a, &a.home_.picks, func(ctx context.Context) ([]ytm.Item, error) {
			var lists [][]ytm.Item
			var failed error
			for _, seed := range seeds {
				songs, err := a.yt.Radio(ctx, seed)
				if err != nil {
					failed = err
					continue
				}
				lists = append(lists, songs)
			}
			// One from each in turn, so that no single song's taste rules.
			var out []ytm.Item
			taken := map[string]bool{}
			for i := 0; len(out) < shelfLimit; i++ {
				more := false
				for _, list := range lists {
					if i < len(list) {
						more = true
						if item := list[i]; item.Kind == ytm.Song && !have[item.VideoID] && !taken[item.VideoID] && len(out) < shelfLimit {
							taken[item.VideoID] = true
							out = append(out, item)
						}
					}
				}
				if !more {
					break
				}
			}
			if len(out) == 0 {
				return nil, failed
			}
			return out, nil
		})
	}

	// The newest releases of the favourites and a few followed artists.
	var ids []string
	for _, artist := range found.artists {
		if artist.id != "" && len(ids) < 5 {
			ids = append(ids, artist.id)
		}
	}
	for _, followed := range a.lists.followed {
		if len(ids) >= 8 {
			break
		}
		if !slices.Contains(ids, followed.ID) {
			ids = append(ids, followed.ID)
		}
	}
	a.home_.radar = loaded[[]ytm.Item]{ticket: a.home_.radar.ticket, value: a.home_.radar.value}
	if len(ids) == 0 {
		a.home_.radar.value = nil
	} else {
		fetch(a, &a.home_.radar, func(ctx context.Context) ([]ytm.Item, error) {
			var out []ytm.Item
			for _, id := range ids {
				page, err := a.yt.Open(ctx, id)
				if err != nil {
					log.Printf("releases of %s: %v", id, err)
					continue
				}
				out = append(out, newest(page)...)
			}
			return out, nil
		})
	}

	// More from the favourites.
	before := map[string][]ytm.Item{}
	for _, row := range a.home_.more {
		before[row.name] = row.songs.value
	}
	a.home_.more = nil
	for _, artist := range found.artists[:min(3, len(found.artists))] {
		row := &artistRow{name: artist.name}
		row.songs.value = before[artist.name]
		a.home_.more = append(a.home_.more, row)
		fetch(a, &row.songs, func(ctx context.Context) ([]ytm.Item, error) {
			sections, err := a.yt.Search(ctx, row.name, ytm.Songs)
			if err != nil {
				return nil, err
			}
			var out []ytm.Item
			for _, section := range sections {
				for _, item := range section.Items {
					if item.Kind == ytm.Song && len(out) < shelfLimit {
						out = append(out, item)
					}
				}
			}
			return out, nil
		})
	}
}

// newest is an artist page's latest single and album, which it lists first.
func newest(page ytm.Page) []ytm.Item {
	var out []ytm.Item
	for _, section := range page.Sections {
		title := strings.ToLower(section.Title)
		if !strings.Contains(title, "single") && !strings.Contains(title, "album") {
			continue
		}
		for _, item := range section.Items {
			if item.Kind == ytm.Album {
				if item.Artist == "" {
					item.Artist = page.Title
				}
				out = append(out, item)
				break
			}
		}
	}
	return out
}
