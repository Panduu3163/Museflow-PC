package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/songcache"
	"museflow/internal/theme"
)

// Songs already played are kept on this PC, so that they start at once and
// need no internet the next time. A copy is fetched while a song streams, once
// it has been listened to for a while.

// keepAfter is how far into a song counts as wanting it kept.
const keepAfter = 30 * time.Second

var cacheSizes = []struct {
	label string
	mb    int
}{{"Off", -1}, {"500 MB", 500}, {"1 GB", 0}, {"2 GB", 2048}, {"5 GB", 5120}}

func cacheBytes(mb int) int64 {
	if mb == 0 {
		mb = 1024
	}
	return int64(mb) << 20
}

// songFolder is where kept songs and pages go: the folder chosen, else the one
// named in song-folder.txt beside the program, else one in the data folder.
// beside is empty for a copy started with its own data folder.
func songFolder(chosen, beside, data string) string {
	if chosen != "" {
		return chosen
	}
	if beside != "" {
		if named, err := os.ReadFile(filepath.Join(beside, "song-folder.txt")); err == nil {
			if path := strings.TrimSpace(strings.TrimPrefix(string(named), "\ufeff")); filepath.IsAbs(path) {
				return path
			}
		}
	}
	return filepath.Join(data, "songs")
}

// openCache starts keeping songs in dir.
func (a *App) openCache(dir string) {
	a.kept = songcache.Open(dir, cacheBytes(a.lib.Settings().SongCacheMB))
	a.homeFile, a.homeSaved = filepath.Join(dir, "home.json"), homeStamp{}
}

// keptCopy is the kept copy of a song, when keeping is on. Looking does not
// count as playing it.
func (a *App) keptCopy(video string) (string, bool) {
	if a.kept == nil || a.kept.Limit() <= 0 {
		return "", false
	}
	return a.kept.Find(video)
}

// keepPlaying fetches a copy of the song streaming now, when it has played
// long enough to be worth one.
func (a *App) keepPlaying() {
	// Saving data, nothing is fetched twice.
	if a.kept == nil || a.kept.Limit() <= 0 || a.keeping || !a.web() || !a.player.Playing() || a.review.preview.on || a.lib.Settings().Quality != "" {
		return
	}
	t, ok := a.track(a.current)
	if !ok || t.Video == "" || t.File != "" || a.copies[t.Video] != "" || a.kept.Has(t.Video) || a.keptTried[t.Video] {
		return
	}
	if _, busy := a.downloading[t.Video]; busy {
		return // one copy is on its way already
	}
	enough := keepAfter
	if t.Seconds > 0 {
		enough = min(enough, time.Duration(t.Seconds/2*float64(time.Second)))
	}
	stream, have := a.streams[t.Video]
	if !have || time.Now().After(stream.Expires) || a.player.Position() < enough {
		return
	}
	a.keeping = true
	if a.keptTried == nil {
		a.keptTried = map[string]bool{}
	}
	a.keptTried[t.Video] = true
	yt, cache, dir := a.yt, a.kept, a.kept.Dir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	a.stopKeeping = cancel
	a.spawn(func() {
		defer cancel()
		_, err := yt.Download(ctx, stream, dir, t.Video, func(float64) {})
		if err == nil {
			cache.Trim(t.Video)
		} else if ctx.Err() == nil {
			log.Printf("keeping %s: %v", t.Video, err)
		}
		a.update(func() { a.keeping = false })
	})
}

// cacheSettings are the rows about kept songs.
func (a *App) cacheSettings(c *ui.Context, s theme.Scheme) {
	st := a.lib.Settings()
	chosen := 2
	var choices []choice
	for i, size := range cacheSizes {
		choices = append(choices, choice{label: "Keep " + size.label, shown: size.label})
		if st.SongCacheMB == size.mb {
			chosen = i
		}
	}
	if picked := a.segments(c, s, "cache-size", choices, chosen); picked != chosen && picked >= 0 {
		st.SongCacheMB = cacheSizes[picked].mb
		a.lib.SetSettings(st)
		a.save()
		if a.kept != nil {
			a.kept.SetLimit(cacheBytes(st.SongCacheMB))
		}
	}
	if a.kept == nil {
		return
	}
	songs, bytes := a.keptSize()
	text(c, count(songs, "song", "songs")+", "+itoa(int(bytes>>20))+" MB, in "+a.kept.Dir(), 12.5, 600, s.OnSurfaceVariant)
	ui.Row(c).Gap(8).Children(func() {
		if button(c, "cache-open", "Open folder", icons.FolderOpen, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.openKeptFolder()
		}
		if button(c, "cache-change", "Change folder", icons.FolderPlus, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.chooseCacheFolder()
		}
		if songs > 0 && button(c, "cache-clear", "Clear", icons.Trash, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.kept.Clear()
			a.keptTried, a.keptAt = nil, time.Time{}
		}
	})
}

// keptSize counts the folder now and then, not on every frame.
func (a *App) keptSize() (int, int64) {
	if time.Since(a.keptAt) > 2*time.Second {
		a.keptSongs, a.keptBytes = a.kept.Size()
		a.keptAt = time.Now()
	}
	return a.keptSongs, a.keptBytes
}

func (a *App) openKeptFolder() {
	dir := a.kept.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.say(err.Error())
		return
	}
	if a.openPath != nil {
		if err := a.openPath(dir); err != nil {
			a.say(err.Error())
		}
	}
}

func (a *App) chooseCacheFolder() {
	if a.win == nil {
		return
	}
	win := a.win
	a.run(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "Choose where played songs are kept", Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() { a.useCacheFolder(paths[0]) })
	})
}

func (a *App) useCacheFolder(dir string) {
	st := a.lib.Settings()
	st.SongFolder = dir
	a.lib.SetSettings(st)
	a.save()
	a.openCache(dir)
	a.keptTried, a.keptAt = nil, time.Time{}
}
