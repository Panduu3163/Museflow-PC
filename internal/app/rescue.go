package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"museflow/internal/library"
)

// YouTube now and then refuses an address it gave, or drops it part way
// through a song. A rescue gets the song going again from where it was.

type rescued struct {
	video string
	tries int
	at    float64 // where the song was at the last try
}

// cacheDir holds songs fetched only so that they could be played.
func (a *App) cacheDir() string { return filepath.Join(filepath.Dir(a.libraryFile), "streamcache") }

// rescue asks for a fresh address first, then fetches the whole song in small
// pieces, which the servers refuse far less. It reports whether it is trying.
func (a *App) rescue(t library.Track, from float64) bool {
	// Far enough on from the last trouble, it counts as new trouble.
	if a.saved.video != t.Video || from > a.saved.at+60 {
		a.saved = rescued{video: t.Video}
	}
	a.saved.tries++
	a.saved.at = from
	delete(a.streams, t.Video)
	delete(a.copies, t.Video)
	a.troubled(t.Video, errors.New("the audio stopped or was refused; trying again"))
	// A kept copy that would not play is no use either.
	a.kept.Remove(t.Video)
	if a.saved.tries > 2 {
		return false
	}
	a.player.Stop()
	// Starting from zero would count as another play.
	from = max(from, 0.001)
	if a.saved.tries == 1 {
		a.fetchStream(t, from)
	} else {
		a.fetchCopy(t, from)
	}
	return true
}

func (a *App) fetchCopy(t library.Track, from float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	a.loading, a.stopLoad = t.ID, cancel
	dir := a.cacheDir()
	a.spawn(func() {
		defer cancel()
		var file string
		s, err := a.yt.Stream(ctx, t.Video)
		if err == nil {
			file, err = a.yt.Download(ctx, s, dir, t.Video, func(float64) {})
		}
		a.update(func() {
			if a.loading != t.ID {
				return
			}
			a.loading, a.stopLoad = 0, nil
			if err != nil {
				log.Printf("fetching %s to play it: %v", t.Video, err)
				a.troubled(t.Video, err)
				a.skipPast(t, err)
				return
			}
			a.copies[t.Video] = file
			a.begin(t, file, from, 0)
		})
	})
}

// copyOf is the fetched copy of a song, if it is still there.
func (a *App) copyOf(video string) (string, bool) {
	file, ok := a.copies[video]
	if !ok {
		return "", false
	}
	_, err := os.Stat(file)
	return file, err == nil
}

// skipPast says a song would not play and moves to the next, as the phone
// does, unless several in a row have failed.
func (a *App) skipPast(t library.Track, err error) {
	a.say(refusal(t.Title, err))
	a.failures++
	if a.failures < min(len(a.queue), 5) && a.index+1 < len(a.queue) {
		a.next(true)
	}
}

// refusal says why a song would not play, in words rather than ffmpeg's.
func refusal(title string, err error) string {
	why := err.Error()
	for _, code := range []string{"403", "410"} {
		if strings.Contains(why, code) {
			why = "YouTube refused its audio (" + code + "). Try again in a moment."
		}
	}
	return "Could not play “" + title + "”: " + why
}
