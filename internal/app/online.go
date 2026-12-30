package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/fsutil"
	"museflow/internal/library"
	"museflow/internal/lyrics"
	"museflow/internal/ytm"
)

// Catalogue is what the app needs from YouTube Music; tests give a made-up
// one.
type Catalogue interface {
	Search(ctx context.Context, query string, filter ytm.Filter) ([]ytm.Section, error)
	Suggestions(ctx context.Context, input string) ([]string, error)
	Home(ctx context.Context, params string) (ytm.Page, error)
	Charts(ctx context.Context, country string) (ytm.Charts, error)
	NewReleases(ctx context.Context) ([]ytm.Section, error)
	SetSession(cookie string) error
	Account(ctx context.Context) (ytm.Account, error)
	Library(ctx context.Context, shelf ytm.Shelf) ([]ytm.Item, error)
	Rate(ctx context.Context, videoID string, like bool) error
	Dislike(ctx context.Context, videoID string) error
	MadeWithAI(ctx context.Context, videoID string) (bool, error)
	AddToPlaylist(ctx context.Context, playlistID, videoID string) error
	RemoveFromPlaylist(ctx context.Context, playlistID, videoID, entry string) error
	CreatePlaylist(ctx context.Context, title string, videoIDs []string) (string, error)
	Open(ctx context.Context, browseID string) (ytm.Page, error)
	Radio(ctx context.Context, videoID string) ([]ytm.Item, error)
	Stream(ctx context.Context, videoID string) (ytm.Stream, error)
	Download(ctx context.Context, s ytm.Stream, dir, name string, progress func(float64)) (string, error)
}

// loaded is something fetched from the internet: on its way, here or failed.
type loaded[T any] struct {
	value         T
	busy, started bool
	problem       string
	ticket        int
}

// fetch fills into with what run returns. A later fetch into the same place
// makes an earlier answer be ignored.
func fetch[T any](a *App, into *loaded[T], run func(ctx context.Context) (T, error)) {
	into.ticket++
	ticket := into.ticket
	into.busy, into.started, into.problem = true, true, ""
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		value, err := run(ctx)
		a.update(func() {
			if into.ticket != ticket {
				return
			}
			into.busy = false
			if err != nil {
				into.problem = err.Error()
				return
			}
			into.value = value
			a.warmPictures(value)
		})
	})
}

type onlineState struct {
	yt Catalogue
	// words looks a song's lyrics up.
	words func(ctx context.Context, title, artist, video string, seconds float64) (lyrics.Lyrics, error)

	// temp holds the online songs on screen that are not in the library; they
	// have ids below zero.
	temp     map[int]library.Track
	tempIDs  map[string]int
	videoIDs map[string]int

	streams  map[string]ytm.Stream
	loading  int // the song whose audio is being asked for
	stopLoad context.CancelFunc
	fetching map[string]bool // streams asked for ahead of time
	saved    rescued
	copies   map[string]string // songs fetched so that they could be played
	askedFor int               // the song whose lyrics were looked up

	downloading map[string]float64
	// stops cancels the downloads under way.
	stops map[string]context.CancelFunc
}

func (a *App) initOnline() {
	a.temp, a.tempIDs = map[int]library.Track{}, map[string]int{}
	a.streams, a.fetching = map[string]ytm.Stream{}, map[string]bool{}
	a.copies = map[string]string{}
	a.downloading = map[string]float64{}
	a.stops = map[string]context.CancelFunc{}
	a.find.list, a.lyricScroll = &ui.ListState{}, &ui.ScrollState{}
	a.spawn = a.run
}

// web says whether the internet is to be used.
func (a *App) web() bool { return a.yt != nil && !a.lib.Settings().Offline }

// songID is the id an online song goes by: the library's when it is there.
func (a *App) songID(item ytm.Item) int {
	if id, ok := a.videoIDs[item.VideoID]; ok {
		return id
	}
	id, ok := a.tempIDs[item.VideoID]
	if !ok {
		id = -len(a.tempIDs) - 1
		a.tempIDs[item.VideoID] = id
	}
	artist := item.Artist
	if artist == "" {
		artist = "Unknown artist"
	}
	a.temp[id] = library.Track{ID: id, Path: "ytm:" + item.VideoID, Video: item.VideoID, Title: item.Title, Artist: artist,
		Album: item.Album, Seconds: item.Seconds, Art: item.Thumbnail, ArtistID: item.ArtistID, AlbumID: item.AlbumID, Artists: creditsOf(item)}
	return id
}

func (a *App) songIDs(items []ytm.Item) []int {
	var out []int
	for _, item := range items {
		if item.Kind == ytm.Song {
			out = append(out, a.songID(item))
		}
	}
	return out
}

// keep puts an online song into the library, so that it can be liked, listed
// and remembered, and returns the id it has from then on.
func (a *App) keep(id int) int {
	if id >= 0 {
		return id
	}
	t, ok := a.temp[id]
	if !ok {
		return 0
	}
	if kept, ok := a.videoIDs[t.Video]; ok {
		a.renumber(id, kept)
		return kept
	}
	t.ID, t.Added = 0, time.Now()
	a.lib.Put(t)
	a.refresh()
	kept := a.videoIDs[t.Video]
	a.renumber(id, kept)
	return kept
}

func (a *App) renumber(from, to int) {
	for i, id := range a.queue {
		if id == from {
			a.queue[i] = to
		}
	}
	for i := range a.before {
		if a.before[i].id == from {
			a.before[i].id = to
		}
	}
	if a.current == from {
		a.current = to
	}
	if a.loading == from {
		a.loading = to
	}
}

// source is where a song's audio can be had right now.
func (a *App) source(t library.Track) (string, bool) {
	if t.Video == "" {
		return t.Path, true
	}
	if t.File != "" {
		if _, err := os.Stat(t.File); err == nil {
			return t.File, true
		}
	}
	if file, ok := a.copyOf(t.Video); ok {
		return file, true
	}
	if file, ok := a.keptCopy(t.Video); ok {
		return file, true
	}
	s, ok := a.streams[t.Video]
	if ok && time.Now().Before(s.Expires) {
		return s.URL, true
	}
	return "", false
}

func (a *App) cancelLoad() {
	if a.stopLoad != nil {
		a.stopLoad()
		a.stopLoad = nil
	}
	a.loading = 0
}

// fetchStream asks for the audio of an online song, then plays it.
func (a *App) fetchStream(t library.Track, from float64) {
	if !a.web() {
		a.say("“" + t.Title + "” is online, and online music is turned off")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	a.loading, a.stopLoad = t.ID, cancel
	a.spawn(func() {
		defer cancel()
		s, err := a.yt.Stream(ctx, t.Video)
		a.update(func() {
			// Another song may have been chosen while this one was fetched.
			if a.loading != t.ID {
				return
			}
			a.loading, a.stopLoad = 0, nil
			if err != nil {
				log.Printf("stream %s: %v", t.Video, err)
				a.troubled(t.Video, err)
				a.skipPast(t, err)
				return
			}
			a.streams[t.Video] = s
			a.traced(t.Video, s)
			if t.Seconds == 0 {
				t.Seconds = s.Seconds
				a.setSeconds(t.ID, s.Seconds)
			}
			a.begin(t, s.URL, from, 0)
		})
	})
}

// setSeconds fills in a length that the list a song came from did not give.
func (a *App) setSeconds(id int, seconds float64) {
	if t, ok := a.temp[id]; ok {
		t.Seconds = seconds
		a.temp[id] = t
		return
	}
	if t, ok := a.track(id); ok {
		t.Seconds = seconds
		a.lib.Put(t)
		a.refresh()
	}
}

// prefetch asks for the next song's audio before this one ends, so that there
// is no gap between them.
func (a *App) prefetch() {
	at := a.following(a.index + 1)
	if !a.web() || !a.player.Playing() || at >= len(a.queue) {
		return
	}
	now, ok := a.track(a.current)
	next, ok2 := a.track(a.queue[at])
	if !ok || !ok2 || next.Video == "" || a.fetching[next.Video] || now.Seconds-a.player.Position().Seconds() > 40 {
		return
	}
	if _, ready := a.source(next); ready {
		return
	}
	a.fetching[next.Video] = true
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		s, err := a.yt.Stream(ctx, next.Video)
		a.update(func() {
			if err == nil {
				a.streams[next.Video] = s
				a.traced(next.Video, s)
				delete(a.fetching, next.Video)
				if next.Seconds <= 0 && s.Seconds > 0 {
					a.setSeconds(next.ID, s.Seconds)
				}
			}
			// A failure stays noted, so that it is not asked four times a
			// second; playing the song asks again.
		})
	})
}

// startRadio plays a song and then others like it.
func (a *App) startRadio(id int) {
	a.playList([]int{id}, 0)
}

func (a *App) downloadDir() string { return filepath.Join(filepath.Dir(a.libraryFile), "downloads") }

// download keeps a copy of an online song for listening without the internet.
func (a *App) download(id int) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	id = a.keep(id)
	t, ok := a.track(id)
	if !ok || t.Video == "" || t.File != "" {
		return
	}
	if _, busy := a.downloading[t.Video]; busy {
		return
	}
	a.say("Downloading “" + t.Title + "”…")
	a.fetchDownload(t, nil)
}

// fetchDownload downloads one song of the library. then, when given, hears how
// it went and speaks for it; a download that is cancelled tells nobody.
func (a *App) fetchDownload(t library.Track, then func(error)) {
	a.downloading[t.Video] = 0
	stream, have := a.streams[t.Video]
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	a.stops[t.Video] = cancel
	a.spawn(func() {
		defer cancel()
		var file string
		var err error
		if !have || time.Now().After(stream.Expires) {
			stream, err = a.yt.Stream(ctx, t.Video)
		}
		if err == nil {
			last := time.Now()
			file, err = a.yt.Download(ctx, stream, a.downloadDir(), t.Video, func(done float64) {
				if time.Since(last) > 250*time.Millisecond {
					last = time.Now()
					a.update(func() { a.downloading[t.Video] = done })
				}
			})
		}
		a.update(func() {
			if errors.Is(ctx.Err(), context.Canceled) && err != nil {
				return // cancelled, which already tidied up
			}
			delete(a.downloading, t.Video)
			delete(a.stops, t.Video)
			if err == nil {
				a.lib.SetFile(t.ID, file)
				a.changed()
			}
			switch {
			case then != nil:
				then(err)
			case err != nil:
				a.say("Could not download “" + t.Title + "”: " + err.Error())
			default:
				a.say("Downloaded “" + t.Title + "”")
			}
		})
	})
}

// cancelDownload stops a download under way; what came so far is thrown away.
func (a *App) cancelDownload(video string) {
	stop := a.stops[video]
	if stop == nil {
		return
	}
	stop()
	delete(a.stops, video)
	delete(a.downloading, video)
	a.say("Download cancelled")
	// The line moves on past a song taken out of it.
	if a.bulk.current == video {
		a.bulk.current = ""
		a.bulk.total--
		a.nextDownload()
	}
}

// removeDownload deletes the kept copy. Only files the app put in its own
// downloads folder are deleted.
func (a *App) removeDownload(id int) {
	t, ok := a.track(id)
	if !ok || t.File == "" {
		return
	}
	a.ask("Remove this download?", "“"+t.Title+"” will need the internet to play again.", "Remove", "", false, func(string) {
		if strings.EqualFold(filepath.Dir(t.File), a.downloadDir()) {
			if err := os.Remove(t.File); err != nil && !os.IsNotExist(err) {
				a.say("Could not remove the file: " + err.Error())
				return
			}
		}
		a.lib.SetFile(t.ID, "")
		a.changed()
	})
}

// findLyrics looks online for the words of the song whose lyrics are on
// screen and that has none of its own. Answers are kept on disk.
func (a *App) findLyrics(t library.Track) {
	if !a.web() || a.words == nil || a.askedFor == t.ID || a.lyricsNow.loading || len(a.lyricsNow.lyrics.Lines) > 0 {
		return
	}
	a.askedFor = t.ID
	a.lyricsNow.loading = true
	// Copies kept before times were checked against the video have another
	// name, and serve only when nothing better can be had.
	kept := a.lyricsKept(t)
	cache, before := kept+".s.lrc", kept+".w.lrc"
	a.spawn(func() {
		var found lyrics.Lyrics
		if data, err := os.ReadFile(cache); err == nil {
			found = lyrics.Parse(string(data))
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			var err error
			if found, err = a.words(ctx, t.Title, t.Artist, t.Video, t.Seconds); err != nil {
				log.Printf("lyrics for %q: %v", t.Title, err)
			}
			if len(found.Lines) > 0 {
				if err := os.MkdirAll(filepath.Dir(cache), 0o700); err == nil {
					_ = fsutil.WriteFileAtomic(cache, []byte(found.LRC()))
				}
			} else if data, err := os.ReadFile(before); err == nil {
				found = lyrics.Parse(string(data))
			}
		}
		a.update(func() {
			if a.lyricsNow.id == t.ID {
				a.lyricsNow.lyrics, a.lyricsNow.loading = found, false
			}
		})
	})
}

// isCurrent says whether t is the song that is playing or about to.
func (a *App) isCurrent(t library.Track) bool {
	if t.ID == a.current {
		return true
	}
	if t.Video == "" {
		return false
	}
	now, ok := a.track(a.current)
	return ok && now.Video == t.Video
}

// downloads lists the songs that have a kept copy.
func downloads(tracks []library.Track) []int {
	var out []library.Track
	for _, t := range tracks {
		if t.Video != "" && t.File != "" {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(x, y library.Track) int {
		return strings.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title))
	})
	ids := make([]int, len(out))
	for i, t := range out {
		ids[i] = t.ID
	}
	return ids
}
