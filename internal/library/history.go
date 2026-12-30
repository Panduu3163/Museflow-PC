package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"museflow/internal/fsutil"
)

// Play is one time a song was started, and how long it was listened to.
type Play struct {
	Track   int       `json:"t"`
	At      time.Time `json:"at"`
	Seconds float64   `json:"s,omitempty"`
}

// historyLimit keeps years of listening without letting the file grow for
// ever.
const historyLimit = 20000

// History returns the plays, oldest first.
func (l *Library) History() []Play {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.data.History)
}

// HistoryInfo is how many plays there are, and a number that changes when
// they do (time added to the latest play aside).
func (l *Library) HistoryInfo() (plays, revision int) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.data.History), l.data.revision
}

// PlayedBefore says whether anything was played before the moment.
func (l *Library) PlayedBefore(moment time.Time) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.ContainsFunc(l.data.History, func(p Play) bool { return p.At.Before(moment) })
}

// AddListened adds time listened to the latest play, if it is of the track.
func (l *Library) AddListened(id int, seconds float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n := len(l.data.History); n > 0 && l.data.History[n-1].Track == id && seconds > 0 {
		l.data.History[n-1].Seconds += seconds
	}
}

// ClearHistory forgets what was played: the history, play counts and dates.
func (l *Library) ClearHistory() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.History = nil
	l.data.revision++
	l.data.Tracks = slices.Clone(l.data.Tracks)
	for i := range l.data.Tracks {
		l.data.Tracks[i].Plays, l.data.Tracks[i].LastPlayed = 0, time.Time{}
	}
}

// Export writes the whole library — songs, likes, playlists, history and
// settings, but not the music itself — to a file.
func (l *Library) Export(file string) error {
	l.mu.RLock()
	raw, err := json.MarshalIndent(l.data, "", " ")
	l.mu.RUnlock()
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(file, raw)
}

// A backup larger than this is not one.
const backupLimit = 256 << 20

// Restore replaces the library with a backup made by Export.
func (l *Library) Restore(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, backupLimit+1))
	if err != nil {
		return err
	}
	var restored data
	if len(raw) > backupLimit || json.Unmarshal(raw, &restored) != nil {
		return errors.New("that file is not a MuseFlow backup")
	}
	if restored.Version != 1 || restored.NextID < 1 {
		return fmt.Errorf("that file is not a MuseFlow backup this version can read")
	}
	seen := map[int]bool{}
	for _, t := range restored.Tracks {
		if t.ID <= 0 || t.ID >= restored.NextID || seen[t.ID] || t.Path == "" {
			return errors.New("the backup is damaged")
		}
		seen[t.ID] = true
	}
	l.mu.Lock()
	restored.revision = l.data.revision + 1
	l.data = restored
	l.mu.Unlock()
	return l.Save()
}
