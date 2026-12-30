package app

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

// Wrapped on the PC is the year as a night sky: the artists are stars, the top
// one a sun with its songs in orbit, the months and hours rings of light. It
// is made for a wide screen and a pointer, and looks nothing like the phone's
// paper collage.

type wrappedArtist struct {
	name  string
	songs []int // the most played first
	plays int
}

type wrappedData struct {
	year int
	// all: too little this year, so it looks over everything. source is set
	// for a year read from the account, which has no times or counts.
	all                 bool
	source              string
	minutes             float64
	plays, songs, names int
	months              [12]float64 // minutes in each
	untimed             int         // plays that came without a listening time
	hours               [24]int
	peak                int
	streak, inDay       int
	day                 time.Time
	top                 []counted // songs
	artists             []wrappedArtist
	sign, about         string
	loyalty, explore    float32
	night               float32

	everyone []wrappedArtist // every artist, the most played first
	days     map[string]int  // plays on each date
	daySongs map[string][]int
	weekdays [7]int // Monday first
	firstID  int    // the first song of the year, and when
	first    time.Time
	topSince time.Time // when the top song was first played
	topTime  float64   // how long was spent with it, in seconds
	// The song played most in a single day.
	repeatID, repeats int
	repeatDay         time.Time
	streakFrom        time.Time
	streakTo          time.Time
	albums            []wrappedAlbum
	race              wrappedRace
}

type wrappedAlbum struct {
	title, artist string
	plays         int
	songs         []int // the most played first
}

// wrappedRace is how the top artists' places changed, month by month.
type wrappedRace struct {
	months []int   // the months with any music, 0 for January
	places [][]int // for each artist, their place in each of those months
}

// period is what the year is called.
func (d *wrappedData) period() string {
	if d.all {
		return "All time"
	}
	return itoa(d.year)
}

// wrappedOf reads one year of the history, or all of it for year 0.
func (a *App) wrappedOf(history []library.Play, year int, at *time.Location) wrappedData {
	d := wrappedData{year: year, all: year == 0}
	perSong := map[int]int{}
	perArtist := map[string]*wrappedArtist{}
	perDay := map[string]int{}
	dates := map[string]time.Time{}
	daily := map[string]map[int]int{}
	monthly := [12]map[string]int{}
	albums := map[string]*wrappedAlbum{}
	since, spent := map[int]time.Time{}, map[int]float64{}
	d.days, d.daySongs = map[string]int{}, map[string][]int{}
	for _, p := range history {
		when := p.At.In(at)
		t, ok := a.track(p.Track)
		if !ok || (year != 0 && when.Year() != year) {
			continue
		}
		d.plays++
		perSong[p.Track]++
		// A play brought from elsewhere may not say how long was heard; the
		// song's length stands in for it.
		heard := p.Seconds
		if heard <= 0 {
			heard = t.Seconds
			d.untimed++
		}
		d.minutes += heard / 60
		d.months[when.Month()-1] += heard / 60
		d.hours[when.Hour()]++
		key := when.Format("2006-01-02")
		perDay[key]++
		dates[key] = time.Date(when.Year(), when.Month(), when.Day(), 12, 0, 0, 0, at)
		d.weekdays[(int(when.Weekday())+6)%7]++
		if daily[key] == nil {
			daily[key] = map[int]int{}
		}
		daily[key][p.Track]++
		if d.first.IsZero() || when.Before(d.first) {
			d.first, d.firstID = when, p.Track
		}
		if was, ok := since[p.Track]; !ok || when.Before(was) {
			since[p.Track] = when
		}
		spent[p.Track] += heard
		if t.Album != "" {
			id := strings.ToLower(t.Album + "|" + headArtist(t.Artist))
			album := albums[id]
			if album == nil {
				album = &wrappedAlbum{title: t.Album, artist: headArtist(t.Artist)}
				albums[id] = album
			}
			album.plays++
			if !slices.Contains(album.songs, p.Track) {
				album.songs = append(album.songs, p.Track)
			}
		}
		if name := headArtist(t.Artist); name != "" && name != "Unknown artist" {
			found := perArtist[strings.ToLower(name)]
			if found == nil {
				found = &wrappedArtist{name: name}
				perArtist[strings.ToLower(name)] = found
			}
			found.plays++
			month := when.Month() - 1
			if monthly[month] == nil {
				monthly[month] = map[string]int{}
			}
			monthly[month][strings.ToLower(name)]++
			if !slices.Contains(found.songs, p.Track) {
				found.songs = append(found.songs, p.Track)
			}
		}
	}
	d.songs = len(perSong)
	for id, n := range perSong {
		t, _ := a.track(id)
		d.top = append(d.top, counted{name: t.Title, id: id, plays: n})
	}
	slices.SortFunc(d.top, func(x, y counted) int { return cmp.Or(cmp.Compare(y.plays, x.plays), cmp.Compare(x.id, y.id)) })
	d.top = d.top[:min(5, len(d.top))]
	for _, found := range perArtist {
		slices.SortStableFunc(found.songs, func(x, y int) int { return cmp.Compare(perSong[y], perSong[x]) })
		d.artists = append(d.artists, *found)
	}
	d.names = len(d.artists)
	slices.SortFunc(d.artists, func(x, y wrappedArtist) int {
		return cmp.Or(cmp.Compare(y.plays, x.plays), cmp.Compare(x.name, y.name))
	})
	d.everyone = d.artists
	d.artists = d.artists[:min(8, len(d.artists))]
	d.race = raceOf(d.artists[:min(5, len(d.artists))], monthly)
	if len(d.top) > 0 {
		d.topSince, d.topTime = since[d.top[0].id], spent[d.top[0].id]
	}
	for _, album := range albums {
		// An album is more than one song of it.
		if len(album.songs) > 1 {
			slices.SortStableFunc(album.songs, func(x, y int) int { return cmp.Compare(perSong[y], perSong[x]) })
			d.albums = append(d.albums, *album)
		}
	}
	slices.SortFunc(d.albums, func(x, y wrappedAlbum) int {
		return cmp.Or(cmp.Compare(y.plays, x.plays), cmp.Compare(x.title, y.title))
	})
	d.albums = d.albums[:min(4, len(d.albums))]
	d.days = perDay

	for hour, n := range d.hours {
		if n > d.hours[d.peak] {
			d.peak = hour
		}
	}
	days := make([]string, 0, len(perDay))
	for key := range perDay {
		days = append(days, key)
	}
	slices.Sort(days)
	for _, key := range days {
		ids := make([]int, 0, len(daily[key]))
		for id := range daily[key] {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(x, y int) int { return cmp.Or(cmp.Compare(daily[key][y], daily[key][x]), cmp.Compare(x, y)) })
		d.daySongs[key] = ids
		if n := daily[key][ids[0]]; n > d.repeats {
			d.repeats, d.repeatID, d.repeatDay = n, ids[0], dates[key]
		}
	}
	run := 0
	var from time.Time
	var before time.Time
	for _, key := range days {
		if perDay[key] > d.inDay {
			d.inDay, d.day = perDay[key], dates[key]
		}
		if !before.IsZero() && before.AddDate(0, 0, 1).Format("2006-01-02") == key {
			run++
		} else {
			run, from = 1, dates[key]
		}
		before = dates[key]
		if run > d.streak {
			d.streak, d.streakFrom, d.streakTo = run, from, before
		}
	}
	d.judge()
	return d
}

// raceOf places the top artists against each other by all they had been played
// up to each month.
func raceOf(artists []wrappedArtist, monthly [12]map[string]int) wrappedRace {
	out := wrappedRace{places: make([][]int, len(artists))}
	total := make([]int, len(artists))
	for month, counts := range monthly {
		if len(counts) == 0 {
			continue
		}
		out.months = append(out.months, month)
		order := make([]int, len(artists))
		for i, artist := range artists {
			total[i] += counts[strings.ToLower(artist.name)]
			order[i] = i
		}
		slices.SortStableFunc(order, func(x, y int) int { return cmp.Compare(total[y], total[x]) })
		for place, i := range order {
			out.places[i] = append(out.places[i], place)
		}
	}
	return out
}

// estimated says enough of the year had no timing that the minutes are only
// about right.
func (d *wrappedData) estimated() bool { return d.untimed*20 > d.plays }

// judge names the listener's sign from how they listened.
func (d *wrappedData) judge() {
	if d.plays == 0 {
		return
	}
	late := 0
	for _, h := range []int{21, 22, 23, 0, 1, 2, 3, 4} {
		late += d.hours[h]
	}
	d.night = float32(late) / float32(d.plays)
	d.explore = float32(d.songs) / float32(d.plays)
	if len(d.artists) > 0 {
		d.loyalty = float32(d.artists[0].plays) / float32(d.plays)
	}
	switch {
	case d.night >= 0.45:
		d.sign, d.about = "The Night Voyager", "When the world goes quiet, you press play. Most of your year happened after dark."
	case d.loyalty >= 0.2:
		d.sign, d.about = "The Devotee", "You know who you love, and you go back to them again and again."
	case d.explore >= 0.6:
		d.sign, d.about = "The Explorer", "Always the next song. You rarely circle the same place twice."
	case d.peak >= 5 && d.peak <= 10:
		d.sign, d.about = "The Early Riser", "Your music starts the day before the day starts you."
	default:
		d.sign, d.about = "The Steady Orbit", "A sure rhythm all year: favourites close, new finds in between."
	}
}

// ----- the sky -----

// skies are the colours of each chapter's nebula.
var skies = [][2]string{
	{"#3a2a8c", "#0f5f8c"}, {"#0f5f8c", "#1f7a5c"}, {"#a0642a", "#8c3a6b"}, {"#5b2aa0", "#2a55a0"},
	{"#2a55a0", "#5b2aa0"}, {"#1f7a5c", "#2a2a8c"}, {"#8c3a6b", "#3a2a8c"}, {"#7c5cff", "#a0642a"},
}

var night = ui.Hex("#05060f")

// spread is a fixed scatter: the same star is always in the same place.
func spread(n, salt int) float64 {
	v := math.Sin(float64(n*131+salt*977)*12.9898) * 43758.5453
	return v - math.Floor(v)
}

// drawSky paints stars over two clouds of colour. drift moves them as the
// story goes on, the near ones further than the far ones.
func drawSky(p *ui.Painter, r ui.Rect, near, far ui.Color, drift float32, at float64, stars int) {
	p.Fill(r, night, 0)
	sway := float32(math.Sin(at * 0.07))
	for _, cloud := range []struct {
		x, y, radius, alpha float32
		c                   ui.Color
	}{
		{0.2 + 0.05*sway - drift*0.1, 0.18, 0.62, 0.55, near},
		{0.84 - 0.04*sway - drift*0.06, 0.86, 0.55, 0.45, far},
	} {
		p.FillRadialGradient(r, ui.RadialGradient{Oklab: true, Center: ui.Point{X: cloud.x, Y: cloud.y}, Radius: r.W * cloud.radius,
			Stops: []ui.GradientStop{{Color: cloud.c.Alpha(cloud.alpha), At: 0}, {Color: cloud.c.Alpha(cloud.alpha * 0.3), At: 0.55}, {Color: cloud.c.Alpha(0), At: 1}}}, 0)
	}
	for i := range stars {
		depth := 0.25 + 0.75*float32(spread(i, 1))
		x := float32(spread(i, 2)) - drift*depth*0.35
		x -= float32(math.Floor(float64(x)))
		y := float32(spread(i, 3))
		size := 0.7 + 2.1*depth*float32(spread(i, 4))
		twinkle := 0.55 + 0.45*float32(math.Sin(at*(0.6+2*spread(i, 5))+spread(i, 6)*6.28))
		p.Fill(ui.Rect{X: r.X + x*r.W, Y: r.Y + y*r.H, W: size, H: size}, white.Alpha(depth*twinkle*0.9), size/2)
	}
}

func seconds() float64 { return float64(time.Now().UnixMilli()%3_600_000) / 1000 }

// orbitPicture paints a cover as a circle of the given centre and width, with
// a halo of light.
func (a *App) orbitPicture(p *ui.Painter, t library.Track, x, y, side float32, halo ui.Color) {
	r := ui.Rect{X: x - side/2, Y: y - side/2, W: side, H: side}
	for i := range 5 {
		grow := float32(5-i) * side * 0.035
		p.Fill(ui.Rect{X: r.X - grow, Y: r.Y - grow, W: r.W + 2*grow, H: r.H + 2*grow}, halo.Alpha(0.05+0.015*float32(i)), side/2+grow)
	}
	from, _ := placeholder(t.Album + t.Artist + t.Title)
	p.Fill(r, from, side/2)
	if picture := a.picture(t, 320); picture != nil {
		p.Clip(r, side/2, func() { a.fadeIn(p, picture.Bitmap, r, false) })
	}
	p.Stroke(r, white.Alpha(0.5), side/2, 1.2)
}

// nearest is the star or planet under the pointer, each given as x, y and
// width, or -1.
func nearest(points [][3]float32, x, y float32) int {
	best, found := float32(math.MaxFloat32), -1
	for i, pt := range points {
		if d := float32(math.Hypot(float64(pt[0]-x), float64(pt[1]-y))); d <= pt[2]/2+10 && d < best {
			best, found = d, i
		}
	}
	return found
}
