package library

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"museflow/internal/fsutil"
)

// Playlist is a named, ordered list of track ids.
type Playlist struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Tracks []int  `json:"tracks"`
	// Source says where an imported playlist came from.
	Source string `json:"source,omitempty"`
}

// Playlists returns a copy of every playlist, in the order they were made.
func (l *Library) Playlists() []Playlist {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := slices.Clone(l.data.Playlists)
	for i := range out {
		out[i].Tracks = slices.Clone(out[i].Tracks)
	}
	return out
}

// CreatePlaylist makes an empty playlist and returns its id, or 0 when the
// name is blank.
func (l *Library) CreatePlaylist(name string) int {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.NextPlaylist++
	l.data.Playlists = append(l.data.Playlists, Playlist{ID: l.data.NextPlaylist, Name: name})
	return l.data.NextPlaylist
}

func (l *Library) changePlaylist(id int, fn func(*Playlist)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.data.Playlists {
		if l.data.Playlists[i].ID == id {
			// A new slice, so that a copy being saved is not written to.
			l.data.Playlists[i].Tracks = slices.Clone(l.data.Playlists[i].Tracks)
			fn(&l.data.Playlists[i])
			return
		}
	}
}

// RenamePlaylist gives a playlist a new name; a blank one is ignored.
func (l *Library) RenamePlaylist(id int, name string) {
	if name = strings.TrimSpace(name); name != "" {
		l.changePlaylist(id, func(p *Playlist) { p.Name = name })
	}
}

// DeletePlaylist removes a playlist. The songs stay in the library.
func (l *Library) DeletePlaylist(id int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Playlists = slices.DeleteFunc(slices.Clone(l.data.Playlists), func(p Playlist) bool { return p.ID == id })
}

// AddToPlaylist appends the tracks not yet on it and says how many it added.
func (l *Library) AddToPlaylist(id int, tracks ...int) (added int) {
	l.changePlaylist(id, func(p *Playlist) {
		for _, t := range tracks {
			if !slices.Contains(p.Tracks, t) {
				p.Tracks = append(p.Tracks, t)
				added++
			}
		}
	})
	return added
}

// RemoveFromPlaylist takes a track off a playlist.
func (l *Library) RemoveFromPlaylist(id, track int) {
	l.changePlaylist(id, func(p *Playlist) {
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t int) bool { return t == track })
	})
}

// MoveInPlaylist moves a track earlier or later.
func (l *Library) MoveInPlaylist(id, track, by int) {
	l.changePlaylist(id, func(p *Playlist) {
		from := slices.Index(p.Tracks, track)
		if from < 0 {
			return
		}
		to := max(0, min(len(p.Tracks)-1, from+by))
		p.Tracks = slices.Delete(p.Tracks, from, from+1)
		p.Tracks = slices.Insert(p.Tracks, to, track)
	})
}

// ExportM3U writes a playlist as a UTF-8 M3U file other players read.
func (l *Library) ExportM3U(id int, file string) error {
	lists := l.Playlists()
	i := slices.IndexFunc(lists, func(p Playlist) bool { return p.ID == id })
	if i < 0 {
		return errors.New("the playlist no longer exists")
	}
	byID := map[int]Track{}
	for _, t := range l.Tracks() {
		byID[t.ID] = t
	}
	var out strings.Builder
	out.WriteString("#EXTM3U\n")
	for _, id := range lists[i].Tracks {
		if t, ok := byID[id]; ok {
			// A newline in a tag would start a line that players read as a path.
			label := strings.NewReplacer("\r", " ", "\n", " ").Replace(t.Artist + " - " + t.Title)
			fmt.Fprintf(&out, "#EXTINF:%d,%s\n%s\n", int(t.Seconds+0.5), label, t.Path)
		}
	}
	return fsutil.WriteFileAtomic(file, []byte(out.String()))
}

// Playlist files larger than this are not playlists.
const m3uLimit = 4 << 20

// ImportM3U makes a playlist from an M3U file, holding those of its entries
// that are in the library. It says how many were not.
func (l *Library) ImportM3U(file string) (id, found, missing int, err error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, 0, 0, err
	}
	defer f.Close()
	byPath := map[string]int{}
	for _, t := range l.Tracks() {
		byPath[strings.ToLower(t.Path)] = t.ID
	}
	var tracks []int
	lines := bufio.NewScanner(io.LimitReader(f, m3uLimit))
	for lines.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(lines.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path := filepath.FromSlash(line)
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(file), path)
		}
		if t, ok := byPath[strings.ToLower(filepath.Clean(path))]; ok {
			tracks = append(tracks, t)
		} else {
			missing++
		}
	}
	if err := lines.Err(); err != nil {
		return 0, 0, 0, err
	}
	if len(tracks) == 0 {
		return 0, 0, missing, errors.New("none of the songs in that playlist are in your library")
	}
	id = l.CreatePlaylist(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
	return id, l.AddToPlaylist(id, tracks...), missing, nil
}

// RemoveFolder stops watching a folder and forgets the songs only it held.
// The files are not touched.
func (l *Library) RemoveFolder(folder string) (removed int) {
	folder = filepath.Clean(folder)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Folders = slices.DeleteFunc(slices.Clone(l.data.Folders), func(f string) bool { return strings.EqualFold(f, folder) })
	under := func(path, dir string) bool {
		return strings.HasPrefix(strings.ToLower(path), strings.ToLower(strings.TrimSuffix(dir, string(filepath.Separator)))+string(filepath.Separator))
	}
	before := len(l.data.Tracks)
	l.data.Tracks = slices.DeleteFunc(slices.Clone(l.data.Tracks), func(t Track) bool {
		return under(t.Path, folder) && !slices.ContainsFunc(l.data.Folders, func(f string) bool { return under(t.Path, f) })
	})
	return before - len(l.data.Tracks)
}
