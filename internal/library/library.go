// Package library keeps the user's local music: folders, tracks, likes and
// play counts, saved as one JSON file that is always replaced atomically.
package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"museflow/internal/fsutil"
	"museflow/internal/proc"
)

// Track is one local recording.
type Track struct {
	ID         int       `json:"id"`
	Path       string    `json:"path"`
	Title      string    `json:"title"`
	Artist     string    `json:"artist"`
	Album      string    `json:"album"`
	Seconds    float64   `json:"seconds"`
	Modified   int64     `json:"modified"`
	Added      time.Time `json:"added"`
	Liked      bool      `json:"liked,omitempty"`
	Plays      int       `json:"plays,omitempty"`
	LastPlayed time.Time `json:"lastPlayed,omitzero"`

	// An online song has the Video it is streamed from, the address of its
	// cover, the pages of its artist and album, and, once downloaded, a File.
	Video    string `json:"video,omitempty"`
	Art      string `json:"art,omitempty"`
	ArtistID string `json:"artistId,omitempty"`
	// Artists are those of the song one by one, when the catalogue listed them.
	Artists []Credit `json:"artists,omitempty"`
	AlbumID string   `json:"albumId,omitempty"`
	File    string   `json:"file,omitempty"`
}

// OnThisPC says whether the song plays without the internet.
func (t Track) OnThisPC() bool { return t.Video == "" || t.File != "" }

// Look is how the app is drawn. The zero value is what the Android app does
// out of the box.
type Look struct {
	Accent    string `json:"accent,omitempty"`    // a hex colour; "" is violet
	FromCover bool   `json:"fromCover,omitempty"` // take the accent from the cover
	Black     bool   `json:"black,omitempty"`     // pure black, for OLED screens
	System    bool   `json:"system,omitempty"`    // light or dark as Windows is
	// Palette is how boldly the colour is used: "" calm, "vibrant",
	// "expressive", "glow" or "neutral". Mono is the one with none.
	Palette string `json:"palette,omitempty"`
	// Codec writes the audio's kind under the timeline.
	Codec bool `json:"codec,omitempty"`
	Mono  bool `json:"mono,omitempty"`
	// Player and Bar are the backgrounds: "" gradient, "solid", "blur",
	// "mesh", "glow", "halo" or "wash".
	Player    string `json:"player,omitempty"`
	Bar       string `json:"bar,omitempty"`
	Seek      string `json:"seek,omitempty"`      // "" slim, "thick", "wavy", "squiggly", "bars", "pulse"
	Transport string `json:"transport,omitempty"` // "", "wheel", "pill"
	Corner    int    `json:"corner,omitempty"`    // of the large cover; 0 is 20, -1 square
	Still     bool   `json:"still,omitempty"`     // less motion
	// Zoom is the size of everything in percent; 0 is 100.
	Zoom      int `json:"zoom,omitempty"`
	LyricSize int `json:"lyricSize,omitempty"` // 0 is 24
	// LyricCentred puts the lines in the middle instead of flush left.
	LyricCentred bool `json:"lyricCentred,omitempty"`
	LyricBlur    bool `json:"lyricBlur,omitempty"` // soften the lines not being sung
}

// Under is what is written beneath each lyric line: the same words in English
// letters, and a translation. The zero value is what the Android app shows.
type Under struct {
	Hidden bool `json:"hidden,omitempty"`
	// NoRoman leaves Hindi and Urdu without English letters; AllScripts gives
	// them to every other alphabet too.
	NoRoman     bool   `json:"noRoman,omitempty"`
	AllScripts  bool   `json:"allScripts,omitempty"`
	NoTranslate bool   `json:"noTranslate,omitempty"`
	To          string `json:"to,omitempty"`      // a language code; "" is English
	Service     string `json:"service,omitempty"` // of the translation
	Literal     bool   `json:"literal,omitempty"` // word for word
}

// Settings are the user's choices.
type Settings struct {
	// SongCacheMB is the room for played songs, kept to replay them: 0 is a
	// gigabyte and less than 0 keeps none. SongFolder is where, when chosen.
	SongCacheMB int    `json:"songCacheMb,omitempty"`
	SongFolder  string `json:"songFolder,omitempty"`
	// ToolChecked is when a newer yt-dlp was last looked for; ToolAuto lets
	// one be installed without asking.
	ToolChecked time.Time `json:"toolChecked,omitzero"`
	ToolAuto    bool      `json:"toolAuto,omitempty"`
	// Notify announces new songs; GlobalKey is Ctrl+Shift+Space anywhere.
	Notify    bool `json:"notify,omitempty"`
	GlobalKey bool `json:"globalKey,omitempty"`
	// SystemTool takes the yt-dlp on the PATH over the one beside the app.
	SystemTool bool `json:"systemTool,omitempty"`
	// Control lets an AI assistant on this PC drive the player.
	Control bool `json:"aiControl,omitempty"`
	// Discord shows the song playing as a status, under the application
	// whose ID is DiscordID.
	Discord   bool   `json:"discord,omitempty"`
	DiscordID string `json:"discordId,omitempty"`
	// Output is the sound device chosen, "" for the system's default, and
	// OutputName what it was called.
	Output     string `json:"output,omitempty"`
	OutputName string `json:"outputName,omitempty"`
	// Keys are the shortcuts the user has changed, by the action's name.
	Keys map[string]string `json:"keys,omitempty"`
	// Disliked are songs not to be played by themselves, by video ID or file
	// path; SkipDisliked and SkipAI say what is passed over.
	Disliked     []string `json:"disliked,omitempty"`
	SkipDisliked bool     `json:"skipDisliked,omitempty"`
	SkipAI       bool     `json:"skipAi,omitempty"`
	// Quality is "" for the best audio, or "medium", "saver" or "low" to
	// spare data.
	Quality string  `json:"quality,omitempty"`
	Under   Under   `json:"lyricUnder,omitzero"`
	Light   bool    `json:"light,omitempty"`
	Volume  float64 `json:"volume"`
	// VolumeCurve says Volume is a place on the slider as heard; before, it
	// was the strength of the signal.
	VolumeCurve bool `json:"volumeCurve,omitempty"`
	// Where listening stopped, to carry on from after a restart.
	Queue []int `json:"queue,omitempty"`
	// How each song of the queue came to be there, its order from before a
	// shuffle, and the online songs in it that are not in the library.
	Slots      []int   `json:"slots,omitempty"`
	Unshuffled []int   `json:"unshuffled,omitempty"`
	QueueSongs []Track `json:"queueSongs,omitempty"`
	Shuffle    bool    `json:"shuffle,omitempty"`
	Repeat     int     `json:"repeat,omitempty"`
	Origin     int     `json:"origin,omitempty"`
	Index      int     `json:"index,omitempty"`
	Position   float64 `json:"position,omitempty"`
	// The equalizer's gains in decibels, loudness evening, playback speed
	// (zero for normal) and seconds of crossfade.
	Gains    [10]float64 `json:"gains,omitzero"`
	Loudness bool        `json:"loudness,omitempty"`
	// Level is the loudness preset; ToneSliders shows the equalizer as Bass,
	// Mid and Treble.
	Level       string  `json:"loudnessLevel,omitempty"`
	ToneSliders bool    `json:"toneSliders,omitempty"`
	Speed       float64 `json:"speed,omitempty"`
	Crossfade   float64 `json:"crossfade,omitempty"`
	// CloseToTray keeps playing when the window is closed.
	CloseToTray bool `json:"closeToTray,omitempty"`
	// Offline turns everything that uses the internet off. NoAutoplay stops
	// similar songs from following an online queue.
	Offline      bool   `json:"offline,omitempty"`
	ChartCountry string `json:"chartCountry,omitempty"`
	// NoLikeSync keeps likes off the signed-in account.
	NoLikeSync bool `json:"noLikeSync,omitempty"`
	Look       Look `json:"look,omitzero"`
	// Control from a phone: the web page, and the Android app's Connect.
	RemoteWeb    bool `json:"remoteWeb,omitempty"`
	PhoneConnect bool `json:"phoneConnect,omitempty"`
	// NoAccountSync stops the library being brought up to date from the
	// connected account; SyncedYTM is when it last was.
	NoAccountSync bool      `json:"noAccountSync,omitempty"`
	SyncedYTM     time.Time `json:"syncedYtm,omitzero"`
	NoAutoplay    bool      `json:"noAutoplay,omitempty"`
	// Sort is the order of the song list: "", "artist", "album", "length" or
	// "added".
	Sort     string `json:"sort,omitempty"`
	SortDown bool   `json:"sortDown,omitempty"`
	// Welcomed says the first-start pages have been seen. NoUpdateCheck
	// stops MuseFlow asking by itself for a newer version, and UpdateTold is
	// the version a notification has already announced.
	Welcomed bool `json:"welcomed,omitempty"`
	// NoHomeCard takes the greeting and the week's listening off Home.
	NoHomeCard    bool   `json:"noHomeCard,omitempty"`
	NoUpdateCheck bool   `json:"noUpdateCheck,omitempty"`
	UpdateTold    string `json:"updateTold,omitempty"`
	// InstalledOn is the day MuseFlow first ran with the rules for Wrapped,
	// HadBefore that it was already in use then, and WrappedClosed the year
	// whose banner was closed.
	InstalledOn string `json:"installedOn,omitempty"`
	// Private is a session in which what is played is not remembered.
	Private bool `json:"private,omitempty"`
	// NoAutoBackup stops the daily copy of the library; BackupDir is a folder
	// of the listener's own that gets a copy too.
	NoAutoBackup  bool   `json:"noAutoBackup,omitempty"`
	BackupDir     string `json:"backupDir,omitempty"`
	HadBefore     bool   `json:"hadBefore,omitempty"`
	WrappedClosed int    `json:"wrappedClosed,omitempty"`
}

type data struct {
	Version  int      `json:"version"`
	Folders  []string `json:"folders"`
	Tracks   []Track  `json:"tracks"`
	NextID   int      `json:"nextId"`
	Settings Settings `json:"settings"`

	History []Play   `json:"history,omitempty"`
	Artists []Artist `json:"artists,omitempty"`
	Albums  []Album  `json:"albums,omitempty"`
	// revision counts changes of the history, so that what is worked out
	// from it can be kept until then. It is not saved.
	revision int

	Playlists    []Playlist `json:"playlists,omitempty"`
	NextPlaylist int        `json:"nextPlaylist,omitempty"`
}

// Library is safe for use from several goroutines.
type Library struct {
	mu   sync.RWMutex
	file string
	data data

	// Save writes are serialised so that an older state never lands last.
	writing sync.Mutex
	// unread marks a library whose file could not be read: saving would put an
	// empty one in its place.
	unread bool
}

// Extensions the scanner picks up; ffmpeg decodes all of them.
var Extensions = []string{".mp3", ".flac", ".m4a", ".aac", ".ogg", ".opus", ".wav", ".wma", ".alac", ".aiff"}

// Open reads the library at file. A missing file is an empty library. A
// damaged one is set aside, and the copy made at the last start that read well
// takes its place. A file that cannot be read at all, held by another program
// for instance, gives an empty library that is never saved over it.
func Open(file string) (*Library, error) {
	l := &Library{file: file, data: data{Version: 1, NextID: 1, Settings: Settings{Volume: 0.6}}}
	raw, err := read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		l.unread = true
		return l, fmt.Errorf("your library could not be read, so nothing will be saved until MuseFlow is restarted: %w", err)
	}
	loaded := l.data
	if err := json.Unmarshal(raw, &loaded); err != nil {
		bad := file + ".damaged"
		if _, err := os.Stat(bad); err == nil {
			bad = file + ".damaged-" + time.Now().Format("20060102-150405")
		}
		if renameErr := os.Rename(file, bad); renameErr != nil {
			l.unread = true
			return l, fmt.Errorf("the library is damaged and could not be set aside: %w", renameErr)
		}
		kept, readErr := read(file + backup)
		again := l.data
		if readErr == nil && json.Unmarshal(kept, &again) == nil {
			l.data = again
			return l, fmt.Errorf("the library was damaged; the copy from an earlier start was brought back, and the damaged one kept as %s", filepath.Base(bad))
		}
		return l, fmt.Errorf("the library was damaged; it was kept as %s and a new one started", filepath.Base(bad))
	}
	l.data = loaded
	// A library with songs is worth a spare.
	if len(loaded.Tracks) > 0 {
		if err := fsutil.WriteFileAtomic(file+backup, raw); err != nil {
			return l, fmt.Errorf("a spare copy of the library could not be made: %w", err)
		}
	}
	return l, nil
}

// backup names the spare copy of the library.
const backup = ".bak"

// read gives a file's contents, trying for a second when another program, such
// as a virus scanner, has it open.
func read(file string) (raw []byte, err error) {
	for attempt := 0; ; attempt++ {
		raw, err = os.ReadFile(file)
		if err == nil || errors.Is(err, fs.ErrNotExist) || attempt == 6 {
			return raw, err
		}
		time.Sleep(time.Duration(attempt+1) * 40 * time.Millisecond)
	}
}

// Save writes the library to disk.
func (l *Library) Save() error {
	if l.unread {
		return errors.New("the library was not read at the start, so it is left as it is")
	}
	l.writing.Lock()
	defer l.writing.Unlock()
	l.mu.RLock()
	raw, err := json.Marshal(l.data)
	l.mu.RUnlock()
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(l.file, raw)
}

// Tracks returns a copy of every track.
func (l *Library) Tracks() []Track {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.data.Tracks)
}

// Folders returns the watched folders.
func (l *Library) Folders() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.data.Folders)
}

// Settings returns the user's choices.
func (l *Library) Settings() Settings {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.data.Settings
}

// SetSettings replaces the user's choices; call Save to keep them.
func (l *Library) SetSettings(s Settings) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Settings = s
}

// AddFolder remembers a folder to scan.
func (l *Library) AddFolder(folder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	folder = filepath.Clean(folder)
	if !slices.ContainsFunc(l.data.Folders, func(f string) bool { return strings.EqualFold(f, folder) }) {
		l.data.Folders = append(l.data.Folders, folder)
	}
}

func (l *Library) change(id int, fn func(*Track)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.data.Tracks {
		if l.data.Tracks[i].ID == id {
			fn(&l.data.Tracks[i])
			return
		}
	}
}

// SetFile notes where an online song was downloaded to; empty forgets it.
func (l *Library) SetFile(id int, file string) { l.change(id, func(t *Track) { t.File = file }) }

// ToggleLike flips the like of a track.
func (l *Library) ToggleLike(id int) { l.change(id, func(t *Track) { t.Liked = !t.Liked }) }

// RecordPlay counts a play of a track at the given time.
func (l *Library) RecordPlay(id int, at time.Time) {
	l.change(id, func(t *Track) {
		t.Plays++
		t.LastPlayed = at
		// change holds the lock.
		if len(l.data.History) >= historyLimit {
			l.data.History = slices.Clone(l.data.History[len(l.data.History)-historyLimit+1:])
		}
		l.data.History = append(l.data.History, Play{Track: id, At: at})
		l.data.revision++
	})
}

// Put adds or replaces tracks by path, as the scanner and tests do.
func (l *Library) Put(tracks ...Track) (added int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	byPath := make(map[string]int, len(l.data.Tracks))
	for i, t := range l.data.Tracks {
		byPath[strings.ToLower(t.Path)] = i
	}
	for _, t := range tracks {
		if i, ok := byPath[strings.ToLower(t.Path)]; ok {
			old := l.data.Tracks[i]
			t.ID, t.Added, t.Liked, t.Plays, t.LastPlayed = old.ID, old.Added, old.Liked, old.Plays, old.LastPlayed
			if t.File == "" {
				t.File = old.File
			}
			if t.Artists == nil && t.Artist == old.Artist {
				t.Artists = old.Artists
			}
			l.data.Tracks[i] = t
			continue
		}
		t.ID = l.data.NextID
		l.data.NextID++
		byPath[strings.ToLower(t.Path)] = len(l.data.Tracks)
		l.data.Tracks = append(l.data.Tracks, t)
		added++
	}
	return added
}

// Result says what a scan changed.
type Result struct {
	Added, Removed, Failed int
}

// Scan reads new and changed files of the watched folders. Files that left a
// folder are forgotten, but only if that folder is still there: an unplugged
// drive must not empty the library.
func (l *Library) Scan(ctx context.Context, ffprobe string, progress func(done, total int)) (Result, error) {
	known := map[string]int64{}
	for _, t := range l.Tracks() {
		known[strings.ToLower(t.Path)] = t.Modified
	}
	type file struct {
		path     string
		modified int64
	}
	var changed []file
	seen := map[string]bool{}
	var present []string
	for _, folder := range l.Folders() {
		if info, err := os.Stat(folder); err != nil || !info.IsDir() {
			continue
		}
		complete := true
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				complete = false
				return nil
			}
			if entry.IsDir() || !slices.Contains(Extensions, strings.ToLower(filepath.Ext(path))) {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			key := strings.ToLower(path)
			seen[key] = true
			if modified, ok := known[key]; !ok || modified != info.ModTime().Unix() {
				changed = append(changed, file{path, info.ModTime().Unix()})
			}
			return nil
		})
		if err != nil {
			return Result{}, err
		}
		if complete {
			present = append(present, strings.ToLower(folder)+string(filepath.Separator))
		}
	}

	var result Result
	read := make([]Track, len(changed))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range 4 {
		wg.Go(func() {
			for i := range jobs {
				track, err := Probe(ctx, ffprobe, changed[i].path)
				mu.Lock()
				if err != nil {
					result.Failed++
				} else {
					track.Modified = changed[i].modified
					track.Added = time.Unix(changed[i].modified, 0)
					read[i] = track
				}
				done++
				if progress != nil {
					progress(done, len(changed))
				}
				mu.Unlock()
			}
		})
	}
	for i := range changed {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Added = l.Put(slices.DeleteFunc(read, func(t Track) bool { return t.Path == "" })...)

	l.mu.Lock()
	before := len(l.data.Tracks)
	l.data.Tracks = slices.DeleteFunc(l.data.Tracks, func(t Track) bool {
		key := strings.ToLower(t.Path)
		return !seen[key] && slices.ContainsFunc(present, func(folder string) bool { return strings.HasPrefix(key, folder) })
	})
	result.Removed = before - len(l.data.Tracks)
	l.mu.Unlock()
	return result, l.Save()
}

// Probe reads the tags and length of one file with ffprobe.
func Probe(ctx context.Context, ffprobe, path string) (Track, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-print_format", "json", "-show_entries", "format=duration:format_tags:stream=codec_type:stream_tags"}
	out, err := proc.Command(ctx, ffprobe, append(append(args, proc.Allow(path)...), path)...).Output()
	if err != nil {
		return Track{}, fmt.Errorf("reading %s: %w", filepath.Base(path), err)
	}
	var info struct {
		Streams []struct {
			Type string            `json:"codec_type"`
			Tags map[string]string `json:"tags"`
		} `json:"streams"`
		Format struct {
			Duration string            `json:"duration"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return Track{}, err
	}
	tags := map[string]string{}
	audio := false
	for _, s := range info.Streams {
		if s.Type == "audio" {
			audio = true
			for k, v := range s.Tags {
				tags[strings.ToLower(k)] = v
			}
		}
	}
	if !audio {
		return Track{}, fmt.Errorf("%s has no audio", filepath.Base(path))
	}
	for k, v := range info.Format.Tags {
		tags[strings.ToLower(k)] = v
	}
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(tags[k]); v != "" {
				return v
			}
		}
		return ""
	}
	t := Track{Path: path, Title: first("title"), Artist: first("artist", "album_artist"), Album: first("album")}
	if t.Title == "" {
		t.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if t.Artist == "" {
		t.Artist = "Unknown artist"
	}
	fmt.Sscan(info.Format.Duration, &t.Seconds)
	return t, nil
}
