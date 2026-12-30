package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// A whole album or playlist is downloaded one song after another: dozens of
// requests at once would look like a program hammering YouTube.

const (
	bulkPause = 1500 * time.Millisecond
	// bulkGiveUp failures in a row mean something is wrong that more songs will
	// not mend.
	bulkGiveUp = 3
)

type bulk struct {
	waiting []library.Track
	// current is the video being fetched, "" between songs.
	current                     string
	total, done, failed, broken int
	// pause is the rest between songs; tests have none.
	pause   time.Duration
	resting bool
}

// wantsDownload are the songs of ids that are online and not yet on this PC or
// on their way.
func (a *App) wantsDownload(ids []int) []library.Track {
	var out []library.Track
	seen := map[string]bool{}
	for _, id := range ids {
		t, ok := a.track(id)
		// A page may still name a song by the number it had before it was in
		// the library.
		if kept, in := a.videoIDs[t.Video]; ok && in {
			t, ok = a.track(kept)
		}
		if !ok || t.Video == "" || t.File != "" || seen[t.Video] || t.Video == a.bulk.current ||
			slices.ContainsFunc(a.bulk.waiting, func(w library.Track) bool { return w.Video == t.Video }) {
			continue
		}
		if _, busy := a.downloading[t.Video]; busy {
			continue
		}
		seen[t.Video] = true
		out = append(out, t)
	}
	return out
}

// downloadAll adds the songs to the line.
func (a *App) downloadAll(ids []int) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	more := a.wantsDownload(ids)
	if len(more) == 0 {
		a.say("Nothing left to download there")
		return
	}
	b := &a.bulk
	b.waiting = append(b.waiting, more...)
	b.total += len(more)
	a.say("Downloading " + songs(len(more)) + "…")
	a.nextDownload()
}

func (a *App) nextDownload() {
	b := &a.bulk
	for b.current == "" && !b.resting {
		if len(b.waiting) == 0 {
			a.endBulk("")
			return
		}
		t := b.waiting[0]
		b.waiting = b.waiting[1:]
		id, kept := a.videoIDs[t.Video]
		if !kept {
			id = a.keep(t.ID)
		}
		now, ok := a.track(id)
		if !ok || now.File != "" {
			b.done++
			continue
		}
		b.current = now.Video
		a.fetchDownload(now, a.bulkDone)
	}
}

// bulkDone moves the line on after a song.
func (a *App) bulkDone(err error) {
	b := &a.bulk
	b.current = ""
	if err == nil {
		b.done, b.broken = b.done+1, 0
	} else {
		b.failed, b.broken = b.failed+1, b.broken+1
		// Asked to show that it is not a program, or failing again and again.
		if b.broken >= bulkGiveUp || strings.Contains(err.Error(), "not a bot") {
			a.endBulk("Stopped downloading: " + err.Error())
			return
		}
	}
	if b.pause <= 0 || len(b.waiting) == 0 {
		a.nextDownload()
		return
	}
	b.resting = true
	pause := b.pause
	a.spawn(func() {
		time.Sleep(pause)
		a.update(func() {
			a.bulk.resting = false
			a.nextDownload()
		})
	})
}

// endBulk says how the line went and forgets it.
func (a *App) endBulk(why string) {
	b := &a.bulk
	if b.total == 0 {
		return
	}
	if why == "" {
		why = "Downloaded " + songs(b.done)
		if b.failed > 0 {
			why += ", " + itoa(b.failed) + " could not be"
		}
	}
	a.say(why)
	*b = bulk{pause: b.pause, resting: b.resting}
}

// stopBulk drops the line and the song being fetched.
func (a *App) stopBulk() {
	video := a.bulk.current
	a.bulk = bulk{pause: a.bulk.pause, resting: a.bulk.resting}
	if video != "" {
		a.cancelDownload(video)
	}
	a.say("Downloading stopped")
}

// bulkButton downloads the songs of a page, or shows how far that has come and
// stops it.
func (a *App) bulkButton(c *ui.Context, s theme.Scheme, key string, ids []int) {
	if b := a.bulk; b.total > 0 {
		label := "Stop · " + itoa(min(b.total, b.done+b.failed+1)) + " of " + itoa(b.total)
		if button(c, key, label, icons.X, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.stopBulk()
		}
		return
	}
	if a.web() && len(a.wantsDownload(ids)) > 0 && button(c, key, "Download", icons.Download, s.SurfaceHighest, s.OnSurface).Clicked() {
		a.downloadAll(ids)
	}
}
