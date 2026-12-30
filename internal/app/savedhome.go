package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"

	"museflow/internal/fsutil"
	"museflow/internal/ytm"
)

// Home's rows from the internet are saved, so that the next start shows them
// at once while fresh ones are on the way, as Echo Music Desktop does.

type savedRow struct {
	Name  string     `json:"name"`
	Songs []ytm.Item `json:"songs"`
}

type savedHome struct {
	// Signed says the rows were an account's, which only that account's next
	// start may show.
	Signed bool       `json:"signed"`
	Feed   ytm.Page   `json:"feed"`
	Picks  []ytm.Item `json:"picks,omitempty"`
	Radar  []ytm.Item `json:"radar,omitempty"`
	More   []savedRow `json:"more,omitempty"`
}

// homeStamp tells one set of rows from another without comparing them.
type homeStamp struct {
	feed         *ytm.Section
	picks, radar *ytm.Item
	more         [3]*ytm.Item
	signed       bool
}

func first[T any](list []T) *T {
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

func (a *App) stampHome() homeStamp {
	stamp := homeStamp{feed: first(a.feed.value.Sections), picks: first(a.home_.picks.value), radar: first(a.home_.radar.value), signed: a.account.signed}
	for i, row := range a.home_.more {
		if i < len(stamp.more) {
			stamp.more[i] = first(row.songs.value)
		}
	}
	return stamp
}

// showSavedHome puts the rows of the last run in place, to be replaced as new
// ones arrive.
func (a *App) showSavedHome() {
	if a.homeFile == "" {
		return
	}
	data, err := os.ReadFile(a.homeFile)
	if err != nil {
		return
	}
	var saved savedHome
	if err := json.Unmarshal(data, &saved); err != nil || saved.Signed != a.account.signed {
		return
	}
	a.feed.value, a.home_.picks.value, a.home_.radar.value = saved.Feed, saved.Picks, saved.Radar
	a.home_.more = nil
	for _, row := range saved.More {
		kept := &artistRow{name: row.Name}
		kept.songs.value = row.Songs
		a.home_.more = append(a.home_.more, kept)
	}
	a.homeSaved = a.stampHome()
}

// forgetSavedHome removes what was saved for an account signed out of.
func (a *App) forgetSavedHome() {
	a.home_.picks.value, a.home_.radar.value, a.home_.more, a.home_.signature = nil, nil, nil, ""
	if a.homeFile == "" {
		return
	}
	if err := os.Remove(a.homeFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("forgetting the saved Home: %v", err)
	}
}

// saveHome writes the rows when new ones have arrived.
func (a *App) saveHome() {
	if a.homeFile == "" || a.feed.busy || a.home_.picks.busy || a.home_.radar.busy || len(a.feed.value.Sections) == 0 {
		return
	}
	for _, row := range a.home_.more {
		if row.songs.busy {
			return
		}
	}
	stamp := a.stampHome()
	if stamp == a.homeSaved {
		return
	}
	a.homeSaved = stamp
	saved := savedHome{Signed: a.account.signed, Feed: a.feed.value, Picks: a.home_.picks.value, Radar: a.home_.radar.value}
	for _, row := range a.home_.more {
		saved.More = append(saved.More, savedRow{row.name, row.songs.value})
	}
	file := a.homeFile
	a.run(func() {
		data, err := json.Marshal(saved)
		if err == nil {
			err = fsutil.WriteFileAtomic(file, data)
		}
		if err != nil {
			log.Printf("saving Home: %v", err)
		}
	})
}
