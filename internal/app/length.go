package app

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"museflow/internal/library"
)

// Some lists do not say how long a song is. It is learnt from what is played:
// the stream says, or ffprobe does of a file.

// lengthText is a song's length, or a blank one while it is not known.
func lengthText(seconds float64) string {
	if seconds <= 0 {
		return "–:––"
	}
	return clock(seconds)
}

// learnLength fills in the length of the song being started.
func (a *App) learnLength(t library.Track, source string) library.Track {
	if t.Seconds > 0 {
		return t
	}
	if s, ok := a.streams[t.Video]; ok && t.Video != "" && s.Seconds > 0 {
		t.Seconds = s.Seconds
		a.setSeconds(t.ID, s.Seconds)
		return t
	}
	if a.ffprobe == "" || (t.Video != "" && source != t.File && source != a.copies[t.Video] && (a.kept == nil || filepath.Dir(source) != a.kept.Dir())) {
		return t
	}
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		probed, err := library.Probe(ctx, a.ffprobe, source)
		if err != nil {
			log.Printf("reading the length of a song: %v", err)
			return
		}
		a.update(func() { a.setSeconds(t.ID, probed.Seconds) })
	})
	return t
}
