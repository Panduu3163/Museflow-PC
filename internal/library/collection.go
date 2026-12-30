package library

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Artist is a followed artist.
type Artist struct {
	ID    string    `json:"id"` // of the artist's page on YouTube Music
	Name  string    `json:"name"`
	Image string    `json:"image,omitempty"`
	Added time.Time `json:"added"`
}

// Album is a saved album.
type Album struct {
	ID     string    `json:"id"` // of the album's page on YouTube Music
	Title  string    `json:"title"`
	Artist string    `json:"artist,omitempty"`
	Image  string    `json:"image,omitempty"`
	Added  time.Time `json:"added"`
}

// Artists returns the followed artists, by name.
func (l *Library) Artists() []Artist {
	l.mu.RLock()
	defer l.mu.RUnlock()
	var out []Artist
	seen := map[string]bool{}
	for _, a := range l.data.Artists {
		a.ID = ArtistPage(a.ID)
		if !seen[a.ID] {
			seen[a.ID] = true
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(x, y Artist) int { return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return out
}

// Albums returns the saved albums, the latest saved first.
func (l *Library) Albums() []Album {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := slices.Clone(l.data.Albums)
	slices.SortStableFunc(out, func(x, y Album) int { return y.Added.Compare(x.Added) })
	return out
}

// ArtistPage gives the id of an artist's public page. An id from an account's
// library view ("MPLAUC…"), as the phone app and the account lists give, only
// opens for that account.
func ArtistPage(id string) string {
	if strings.HasPrefix(id, "MPLAUC") {
		return strings.TrimPrefix(id, "MPLA")
	}
	return id
}

// Follow adds artists not yet followed and says how many it added.
func (l *Library) Follow(artists ...Artist) (added int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	have := map[string]bool{}
	for _, a := range l.data.Artists {
		have[ArtistPage(a.ID)] = true
	}
	next := slices.Clone(l.data.Artists)
	for _, a := range artists {
		a.ID = ArtistPage(a.ID)
		if a.ID == "" || a.Name == "" || have[a.ID] {
			continue
		}
		have[a.ID] = true
		if a.Added.IsZero() {
			a.Added = time.Now()
		}
		next = append(next, a)
		added++
	}
	l.data.Artists = next
	return added
}

// Unfollow stops following an artist.
func (l *Library) Unfollow(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Artists = slices.DeleteFunc(slices.Clone(l.data.Artists), func(a Artist) bool { return ArtistPage(a.ID) == ArtistPage(id) })
}

// SaveAlbums adds albums not yet saved and says how many it added.
func (l *Library) SaveAlbums(albums ...Album) (added int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	have := map[string]bool{}
	for _, a := range l.data.Albums {
		have[a.ID] = true
	}
	next := slices.Clone(l.data.Albums)
	for _, a := range albums {
		if a.ID == "" || a.Title == "" || have[a.ID] {
			continue
		}
		have[a.ID] = true
		if a.Added.IsZero() {
			a.Added = time.Now()
		}
		next = append(next, a)
		added++
	}
	l.data.Albums = next
	return added
}

// RemoveAlbum takes an album off the saved ones.
func (l *Library) RemoveAlbum(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Albums = slices.DeleteFunc(slices.Clone(l.data.Albums), func(a Album) bool { return a.ID == id })
}

// Like marks songs as liked; it never takes a like away. It returns how many
// were not liked before.
func (l *Library) Like(ids ...int) (added int) {
	want := map[int]bool{}
	for _, id := range ids {
		want[id] = true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.data.Tracks {
		if t := &l.data.Tracks[i]; want[t.ID] && !t.Liked {
			t.Liked = true
			added++
		}
	}
	return added
}

// ImportPlaylist makes the playlist that came from source, or brings it up to
// date when it was imported before. Songs the user added themselves stay.
func (l *Library) ImportPlaylist(name, source string, ids []int) (id int) {
	name = strings.TrimSpace(name)
	if name == "" || len(ids) == 0 {
		return 0
	}
	l.mu.Lock()
	at := -1
	if source != "" {
		at = slices.IndexFunc(l.data.Playlists, func(p Playlist) bool { return p.Source == source })
	}
	if at >= 0 {
		id = l.data.Playlists[at].ID
		l.mu.Unlock()
	} else {
		// Two playlists with one name stay two playlists.
		taken := map[string]bool{}
		for _, p := range l.data.Playlists {
			taken[strings.ToLower(p.Name)] = true
		}
		unique := name
		for n := 2; taken[strings.ToLower(unique)]; n++ {
			unique = name + " (" + strconv.Itoa(n) + ")"
		}
		l.data.NextPlaylist++
		id = l.data.NextPlaylist
		l.data.Playlists = append(l.data.Playlists, Playlist{ID: id, Name: unique, Source: source})
		l.mu.Unlock()
	}
	l.AddToPlaylist(id, ids...)
	return id
}

// Heard is a play recorded elsewhere.
type Heard struct {
	Track   int
	At      time.Time
	Seconds float64
}

// Recall marks songs heard elsewhere at times that are not known, the latest
// first, so that they show as recent. It adds nothing to the history or the
// counts, and leaves songs heard here as they are.
func (l *Library) Recall(ids []int, latest time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	at := map[int]time.Time{}
	for i, id := range ids {
		if _, ok := at[id]; !ok {
			at[id] = latest.Add(-time.Duration(i+1) * time.Minute)
		}
	}
	tracks := l.data.Tracks
	for i := range tracks {
		if t, ok := at[tracks[i].ID]; ok && tracks[i].LastPlayed.IsZero() {
			tracks[i].LastPlayed = t
		}
	}
}

// AddHistory merges plays made elsewhere into the history. A play already
// there, of the same song at the same moment, is not added again, so the same
// backup can be restored twice.
func (l *Library) AddHistory(plays []Heard) (added int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	type key struct {
		track int
		at    int64
	}
	have := map[key]bool{}
	for _, p := range l.data.History {
		have[key{p.Track, p.At.UnixMilli()}] = true
	}
	byID := map[int]int{}
	for i, t := range l.data.Tracks {
		byID[t.ID] = i
	}
	next := slices.Clone(l.data.History)
	tracks := slices.Clone(l.data.Tracks)
	for _, p := range plays {
		i, ok := byID[p.Track]
		k := key{p.Track, p.At.UnixMilli()}
		if !ok || p.At.IsZero() || have[k] {
			continue
		}
		have[k] = true
		next = append(next, Play{Track: p.Track, At: p.At, Seconds: max(0, p.Seconds)})
		tracks[i].Plays++
		if p.At.After(tracks[i].LastPlayed) {
			tracks[i].LastPlayed = p.At
		}
		added++
	}
	slices.SortStableFunc(next, func(x, y Play) int { return x.At.Compare(y.At) })
	if len(next) > historyLimit {
		next = next[len(next)-historyLimit:]
	}
	l.data.History, l.data.Tracks = next, tracks
	l.data.revision++
	return added
}
