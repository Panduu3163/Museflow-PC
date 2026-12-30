package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// watchFolders starts and stops watches so that there is one for each music
// folder: songs copied in or deleted show up without being asked for.
func (a *App) watchFolders() {
	if !a.watching {
		return
	}
	folders := a.lib.Folders()
	for folder, stop := range a.watchers {
		if !slices.Contains(folders, folder) {
			stop()
			delete(a.watchers, folder)
		}
	}
	for _, folder := range folders {
		if a.watchers[folder] != nil {
			continue
		}
		ctx, stop := context.WithCancel(context.Background())
		a.watchers[folder] = stop
		go func() {
			// Hints say only that something changed; the scan finds out what,
			// so the watch keeps no picture of the folder in memory.
			w, err := mygo.WatchFiles(ctx, folder, mygo.FileWatchOptions{
				Recursive: true, HintsOnly: true, Debounce: 2 * time.Second, MaxDelay: 20 * time.Second,
			})
			if err != nil {
				log.Printf("watching %s: %v", folder, err)
				return
			}
			defer w.Close()
			for {
				if _, err := w.Next(ctx); err != nil {
					return
				}
				a.update(func() { a.scanFolders(true) })
			}
		}()
	}
}

// drop takes files and folders dragged in from Explorer: folders are added
// and watched, songs are added by themselves, and .m3u and .csv files become
// playlists.
func (a *App) drop(paths []string) {
	var files, lists []string
	folders := 0
	for _, path := range paths {
		info, err := os.Stat(path)
		ext := strings.ToLower(filepath.Ext(path))
		switch {
		case err != nil:
		case info.IsDir():
			a.lib.AddFolder(path)
			folders++
		case ext == ".m3u" || ext == ".m3u8":
			lists = append(lists, path)
		case ext == ".csv":
			a.importCSV(path)
			return
		case slices.Contains(library.Extensions, ext):
			files = append(files, path)
		}
	}
	switch {
	case folders > 0:
		a.save()
		a.watchFolders()
		a.scanFolders(false)
	case len(files) == 0 && len(lists) == 0:
		a.say("Drop music files, folders or playlists")
	}
	if len(files) == 0 {
		for _, list := range lists {
			a.importPlaylist(list)
		}
		return
	}
	if a.ffprobe == "" {
		a.say("ffprobe was not found, so music cannot be read")
		return
	}
	a.run(func() {
		var read []library.Track
		failed := 0
		for _, path := range files {
			t, err := library.Probe(context.Background(), a.ffprobe, path)
			info, statErr := os.Stat(path)
			if err != nil || statErr != nil {
				failed++
				continue
			}
			t.Modified, t.Added = info.ModTime().Unix(), time.Now()
			read = append(read, t)
		}
		a.update(func() {
			a.lib.Put(read...)
			a.changed()
			// Playlists dropped with their songs can find them now.
			for _, list := range lists {
				a.importPlaylist(list)
			}
			if failed > 0 {
				a.say(itoa(failed) + " could not be read")
			} else {
				a.say("Added " + songs(len(read)))
			}
			// Nothing was playing, so start what was just dropped.
			if a.current == 0 && len(read) > 0 {
				a.playList(a.idsOf(read), 0)
			}
		})
	})
}

func (a *App) idsOf(tracks []library.Track) []int {
	var out []int
	for _, want := range tracks {
		for _, t := range a.tracks {
			if strings.EqualFold(t.Path, want.Path) {
				out = append(out, t.ID)
				break
			}
		}
	}
	return out
}

func (a *App) removeFolder(folder string) {
	if a.scan != nil {
		a.say("Wait for the scan to finish")
		return
	}
	a.ask("Remove this folder?", folder+"\n\nIts songs leave the library. The files stay on your PC.", "Remove", "", false, func(string) {
		n := a.lib.RemoveFolder(folder)
		a.watchFolders()
		a.changed()
		a.say(songs(n) + " removed from the library")
	})
}

// dropZone makes el take dropped files, and says so while they are over it.
func (a *App) dropZone(c *ui.Context, s theme.Scheme, el ui.Element) {
	if paths := el.DroppedFiles(); len(paths) > 0 {
		a.drop(paths)
	}
	if !el.FileDragOver() {
		return
	}
	ui.Box(c.Key("drop")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough().
		Background(s.Background.Alpha(0.86)).Children(func() {
		// Every part is click-through: one that was not would take the drag
		// away from the window behind and the notice would flicker.
		ui.Column(c).Center().Gap(14).Padding(36, 56, 36, 56).Radius(theme.RadiusXXL).
			Border(2, s.Primary).Background(s.SurfaceHigh).PassThrough().Children(func() {
			ui.Icon(c, icons.FolderPlus).FontSize(40).TextColor(s.Primary).PassThrough()
			poster(c, "Drop your music", 30, s.OnSurface).PassThrough()
			text(c, "Songs, folders and .m3u playlists", 14, 600, s.OnSurfaceVariant).PassThrough()
		})
	})
}
