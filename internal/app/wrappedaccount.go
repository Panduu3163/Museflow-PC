package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"museflow/internal/fsutil"
	"museflow/internal/ytm"
)

// The year of someone new to MuseFlow who is signed in, read from the YouTube
// Music account: its own Recap playlist, or else its recent history and likes.
// It says what was listened to, but not when or how often.

const (
	recapSource   = "recap"
	historySource = "history"

	accountMinSongs = 5
	accountMaxSongs = 100
	// What was read this long ago is read again.
	accountFresh = 6 * time.Hour
)

// accountSongs is a year as kept on this PC.
type accountSongs struct {
	Year    int        `json:"year"`
	Who     string     `json:"who"`
	Source  string     `json:"source"`
	Fetched time.Time  `json:"fetched"`
	Songs   []ytm.Item `json:"songs"`
}

type accountYear struct {
	// file keeps the year between runs; empty keeps nothing.
	file      string
	found     accountSongs
	preparing bool
	// failed or tooLittle say how the last reading ended, and tried when.
	failed, tooLittle bool
	tried             time.Time
	who               string
	ticket            int
}

func (y *accountYear) ready() bool { return len(y.found.Songs) > 0 }

func (a *App) accountKey() string { return a.account.who.Name + "|" + a.account.who.Handle }

// forgetAccountYear drops what was read from an account.
func (a *App) forgetAccountYear() {
	a.yearly = accountYear{file: a.yearly.file, ticket: a.yearly.ticket + 1}
	if a.yearly.file != "" {
		if err := os.Remove(a.yearly.file); err != nil && !os.IsNotExist(err) {
			log.Printf("forgetting the account's year: %v", err)
		}
	}
}

// prepareAccountYear shows what is stored and reads it again when it is old or
// missing. again asks even after a failure.
func (a *App) prepareAccountYear(again bool) {
	if !a.account.signed || a.yt == nil {
		return
	}
	now, who := a.today(), a.accountKey()
	y := &a.yearly
	if y.who != who {
		*y = accountYear{file: y.file, who: who, ticket: y.ticket + 1}
		if raw, err := os.ReadFile(y.file); y.file != "" && err == nil {
			var kept accountSongs
			if json.Unmarshal(raw, &kept) == nil && kept.Who == who && kept.Year == now.Year() {
				y.found, y.tried = kept, kept.Fetched
			}
		}
	}
	if y.preparing || !a.web() || (!again && !y.tried.IsZero() && now.Sub(y.tried) < accountFresh) {
		return
	}
	y.preparing, y.failed, y.tooLittle, y.tried = true, false, false, now
	y.ticket++
	ticket, year, client, file := y.ticket, now.Year(), a.yt, y.file
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		source, songs, err := readAccountYear(ctx, client, year)
		a.update(func() {
			y := &a.yearly
			if y.ticket != ticket {
				return // signed out, or somebody else signed in
			}
			y.preparing = false
			switch {
			case err != nil:
				log.Printf("reading the account's year: %v", err)
				y.failed = true
			case len(songs) == 0:
				y.tooLittle = true
			default:
				y.found = accountSongs{Year: year, Who: who, Source: source, Fetched: now, Songs: songs}
				raw, err := json.Marshal(y.found)
				if err == nil && file != "" {
					err = fsutil.WriteFileAtomic(file, raw)
				}
				if err != nil {
					log.Printf("keeping the account's year: %v", err)
				}
			}
		})
	})
}

// isYearRecap tells the yearly Recap from a seasonal one. Recap playlists keep
// their id prefix in every language.
func isYearRecap(title, id string, year int) bool {
	name := strings.ToLower(title)
	short := fmt.Sprintf("%02d", year%100)
	if !strings.Contains(name, itoa(year)) && !strings.Contains(name, "'"+short) && !strings.Contains(name, "’"+short) {
		return false
	}
	for _, part := range []string{"spring", "summer", "autumn", "fall", "winter", "month", "week"} {
		if strings.Contains(name, part) {
			return false
		}
	}
	return strings.Contains(name, "recap") || strings.HasPrefix(strings.TrimPrefix(id, "VL"), "LRYR")
}

// rankFromHistory orders songs from the account's history and likes, both
// newest first. A song heard on several days counts for more than one heard
// once, and a like lifts it above an unliked one.
func rankFromHistory(history, liked []ytm.Item) []ytm.Item {
	type seen struct {
		item  ytm.Item
		score int
	}
	var all []*seen
	byID := map[string]*seen{}
	add := func(item ytm.Item, score int) {
		if item.VideoID == "" {
			return
		}
		found := byID[item.VideoID]
		if found == nil {
			found = &seen{item: item}
			byID[item.VideoID], all = found, append(all, found)
		}
		found.score += score
	}
	for _, item := range history {
		add(item, 2)
	}
	once := map[string]bool{}
	for _, item := range liked {
		if !once[item.VideoID] {
			once[item.VideoID] = true
			add(item, 1)
		}
	}
	slices.SortStableFunc(all, func(x, y *seen) int { return cmp.Compare(y.score, x.score) })
	out := make([]ytm.Item, 0, min(len(all), accountMaxSongs))
	for _, s := range all[:min(len(all), accountMaxSongs)] {
		out = append(out, s.item)
	}
	return out
}

// readAccountYear gives the account's songs of the year, best first, and none
// when it has too little to make a Wrapped from.
func readAccountYear(ctx context.Context, yt Catalogue, year int) (string, []ytm.Item, error) {
	if songs := recapSongs(ctx, yt, year); songs != nil {
		return recapSource, songs, nil
	}
	history, historyErr := yt.Library(ctx, ytm.History)
	liked, likedErr := yt.Library(ctx, ytm.LikedSongs)
	// Both failing is a connection or sign-in problem, not an empty account.
	if historyErr != nil && likedErr != nil {
		return "", nil, historyErr
	}
	ranked := rankFromHistory(history, liked)
	if len(ranked) < accountMinSongs {
		return "", nil, nil
	}
	return historySource, ranked, nil
}

// recapSongs is YouTube Music's own ranking of the year, when it has made one.
func recapSongs(ctx context.Context, yt Catalogue, year int) []ytm.Item {
	var candidates []string
	add := func(item ytm.Item) {
		if item.Kind == ytm.Playlist && isYearRecap(item.Title, item.BrowseID, year) && !slices.Contains(candidates, item.BrowseID) {
			candidates = append(candidates, item.BrowseID)
		}
	}
	// Saved to the library.
	if saved, err := yt.Library(ctx, ytm.SavedPlaylists); err == nil {
		for _, item := range saved {
			add(item)
		}
	}
	// Or only offered on YouTube Music's own Home.
	if len(candidates) == 0 {
		if page, err := yt.Home(ctx, ""); err == nil {
			for _, section := range page.Sections {
				for _, item := range section.Items {
					add(item)
				}
			}
		}
	}
	for _, id := range candidates {
		page, err := yt.Open(ctx, id)
		if err != nil {
			continue
		}
		if songs := page.Songs(); len(songs) >= accountMinSongs {
			return songs[:min(len(songs), accountMaxSongs)]
		}
	}
	return nil
}

// wrappedFromAccount makes a year of the account's songs. They join the
// library as online songs do, so that they can be shown and played.
func (a *App) wrappedFromAccount() wrappedData {
	found := a.yearly.found
	d := wrappedData{year: found.Year, source: found.Source}
	artists := map[string]*wrappedArtist{}
	var order []string
	albums := map[string]*wrappedAlbum{}
	var albumOrder []string
	for _, id := range a.addSongs(found.Songs) {
		t, ok := a.track(id)
		if !ok {
			continue
		}
		d.songs++
		if len(d.top) < 5 {
			d.top = append(d.top, counted{name: t.Title, id: id})
		}
		if t.Album != "" {
			key := strings.ToLower(t.Album + "|" + headArtist(t.Artist))
			album := albums[key]
			if album == nil {
				album = &wrappedAlbum{title: t.Album, artist: headArtist(t.Artist)}
				albums[key], albumOrder = album, append(albumOrder, key)
			}
			album.plays++
			album.songs = append(album.songs, id)
		}
		if name := headArtist(t.Artist); name != "" && name != "Unknown artist" {
			key := strings.ToLower(name)
			artist := artists[key]
			if artist == nil {
				artist = &wrappedArtist{name: name}
				artists[key], order = artist, append(order, key)
			}
			// For an account's year an artist's weight is their songs.
			artist.plays++
			artist.songs = append(artist.songs, id)
		}
	}
	// A tie keeps the higher ranked song's artist and album first.
	for _, key := range order {
		d.artists = append(d.artists, *artists[key])
	}
	slices.SortStableFunc(d.artists, func(x, y wrappedArtist) int { return cmp.Compare(y.plays, x.plays) })
	d.names, d.everyone = len(d.artists), d.artists
	d.artists = d.artists[:min(8, len(d.artists))]
	for _, key := range albumOrder {
		if album := albums[key]; len(album.songs) > 1 {
			d.albums = append(d.albums, *album)
		}
	}
	slices.SortStableFunc(d.albums, func(x, y wrappedAlbum) int { return cmp.Compare(y.plays, x.plays) })
	d.albums = d.albums[:min(4, len(d.albums))]
	d.judgeAccount()
	return d
}

// judgeAccount names the listener from a ranking alone.
func (d *wrappedData) judgeAccount() {
	if d.songs == 0 {
		return
	}
	d.explore = float32(d.names) / float32(d.songs)
	if len(d.artists) > 0 {
		d.loyalty = float32(d.artists[0].plays) / float32(d.songs)
	}
	switch {
	case d.explore >= 0.65:
		d.sign, d.about = "The Explorer", "Many different artists made your year."
	case d.loyalty >= 0.25:
		d.sign, d.about = "The Devotee", "A few artists made up most of your year."
	default:
		d.sign, d.about = "The Steady Orbit", "Your year spread across many artists and records."
	}
}

// madeFrom says where an account's year came from.
func (d *wrappedData) madeFrom() string {
	if d.source == recapSource {
		return "Made from your YouTube Music Recap."
	}
	return "Made from your recent YouTube Music history and likes."
}

// tally writes how much an artist or album holds: plays, or for an account's
// year, which has no counts, songs.
func (d *wrappedData) tally(n int) string {
	if d.source != "" {
		return songs(n)
	}
	return plays(n)
}
