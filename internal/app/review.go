package app

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"museflow/internal/fsutil"
	"museflow/internal/imports"
	"museflow/internal/library"
	"museflow/internal/ytm"
)

// Songs to check: what an import was not sure of waits here with the nearest
// songs found. What the listener decides is remembered, so that fetching the
// same list again neither asks twice nor drops what was chosen.

// reviewItem is one song waiting, and where it belongs once chosen.
type reviewItem struct {
	Want   imports.Track `json:"want"`
	List   string        `json:"list"`
	Source string        `json:"source"`
	Liked  bool          `json:"liked,omitempty"`
	Near   []ytm.Item    `json:"near,omitempty"`
}

func (r reviewItem) key() string { return r.Source + "\x00" + imports.Key(r.Want) }

// How a waiting song is listed.
const (
	reviewGood = iota
	reviewUnsure
	reviewNone
)

func (r reviewItem) kind() int {
	switch {
	case len(r.Near) == 0:
		return reviewNone
	case imports.Likely(r.Near[0], r.Want):
		return reviewGood
	}
	return reviewUnsure
}

type reviewData struct {
	Items []reviewItem `json:"items"`
	// Chosen and Skipped are by imports.Key.
	Chosen  map[string]ytm.Item `json:"chosen"`
	Skipped map[string]bool     `json:"skipped"`
}

// reviewState is read by fetches in the background, so it is locked.
type reviewState struct {
	mu   sync.Mutex
	file string
	read bool
	data reviewData

	// The page: whether it is shown, which of the three lists, the song opened
	// and how alike an unsure song must be to be added with the rest.
	open     bool
	shown    int
	expanded string
	atLeast  int
	preview  preview
	list     *ui.ListState
}

// load reads the file once; it is called with the lock held.
func (r *reviewState) load() {
	if r.read {
		return
	}
	r.read = true
	if r.file != "" {
		raw, err := os.ReadFile(r.file)
		if err == nil {
			err = json.Unmarshal(raw, &r.data)
		}
		if err != nil && !os.IsNotExist(err) {
			log.Printf("reading the songs to check: %v", err)
		}
	}
	if r.data.Chosen == nil {
		r.data.Chosen = map[string]ytm.Item{}
	}
	if r.data.Skipped == nil {
		r.data.Skipped = map[string]bool{}
	}
}

// change alters what is kept and writes it.
func (r *reviewState) change(do func(*reviewData)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	do(&r.data)
	if r.file == "" {
		return
	}
	raw, err := json.Marshal(r.data)
	if err == nil {
		err = fsutil.WriteFileAtomic(r.file, raw)
	}
	if err != nil {
		log.Printf("keeping the songs to check: %v", err)
	}
}

// waiting are the songs to be checked.
func (r *reviewState) waiting() []reviewItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	return slices.Clone(r.data.Items)
}

// decided is what was said before about a wanted song.
func (r *reviewState) decided(t imports.Track) (chosen ytm.Item, skipped bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.load()
	key := imports.Key(t)
	return r.data.Chosen[key], r.data.Skipped[key]
}

// keepUnsure lists what a fetch was not sure of. A song already waiting for
// the same list is replaced.
func (a *App) keepUnsure(lists []matchedList) {
	var fresh []reviewItem
	for _, l := range lists {
		fresh = append(fresh, l.unsure...)
	}
	if len(fresh) == 0 {
		return
	}
	a.review.change(func(d *reviewData) {
		at := map[string]int{}
		for i, item := range d.Items {
			at[item.key()] = i
		}
		for _, item := range fresh {
			if i, ok := at[item.key()]; ok {
				d.Items[i] = item
				continue
			}
			at[item.key()] = len(d.Items)
			d.Items = append(d.Items, item)
		}
	})
}

// toCheck counts a fetch's songs waiting to be checked.
func toCheck(lists []matchedList) (n int) {
	for _, l := range lists {
		n += len(l.unsure)
	}
	return n
}

// useMatches puts the chosen songs where they belong.
func (a *App) useMatches(picked []reviewItem, choice func(reviewItem) ytm.Item) {
	if len(picked) == 0 {
		return
	}
	type list struct {
		name  string
		liked bool
		songs []ytm.Item
	}
	lists := map[string]*list{}
	var order []string
	done := map[string]bool{}
	for _, item := range picked {
		l := lists[item.Source]
		if l == nil {
			l = &list{name: item.List, liked: item.Liked}
			lists[item.Source], order = l, append(order, item.Source)
		}
		l.songs = append(l.songs, choice(item))
		done[item.key()] = true
	}
	for _, source := range order {
		l := lists[source]
		ids := a.addSongs(l.songs)
		if l.liked {
			a.lib.Like(ids...)
			continue
		}
		at := slices.IndexFunc(a.lib.Playlists(), func(p library.Playlist) bool { return p.Source == source })
		if at >= 0 {
			a.lib.AddToPlaylist(a.lib.Playlists()[at].ID, ids...)
		} else {
			a.lib.ImportPlaylist(l.name, source, ids)
		}
	}
	a.review.change(func(d *reviewData) {
		for _, item := range picked {
			d.Chosen[imports.Key(item.Want)] = choice(item)
		}
		d.Items = slices.DeleteFunc(d.Items, func(item reviewItem) bool { return done[item.key()] })
	})
	a.changed()
	a.save()
	a.say("Added " + count(len(picked), "song", "songs"))
}

// skipMatches drops songs from the list for good.
func (a *App) skipMatches(dropped []reviewItem) {
	done := map[string]bool{}
	for _, item := range dropped {
		done[item.key()] = true
	}
	a.review.change(func(d *reviewData) {
		for _, item := range dropped {
			d.Skipped[imports.Key(item.Want)] = true
		}
		d.Items = slices.DeleteFunc(d.Items, func(item reviewItem) bool { return done[item.key()] })
	})
}

// wantedName is a wanted song as one line.
func wantedName(t imports.Track) string {
	if len(t.Artists) == 0 {
		return t.Title
	}
	return t.Title + " · " + strings.Join(t.Artists, ", ")
}
