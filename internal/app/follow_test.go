package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/lyrics"
)

// Coming back to lyrics left elsewhere must not wait for the next line.
func TestTheLyricsReturnToTheSungLineByThemselves(t *testing.T) {
	a, player := fixtureApp(t, "")
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{At: float64(5 * i), Text: "line " + itoa(i)})
	}
	a.playList(a.lists.all, 0)
	a.lyricsNow.id, a.lyricsNow.lyrics = a.current, lyrics.Lyrics{Lines: lines, Synced: true}
	player.at = 101 * time.Second
	tt := ui.NewTester(a.view, 1280, 820)
	a.openPlayer()
	frames(tt, 2*time.Second)
	sung, ok := tt.Find("line 20")
	if !ok || a.lyricsNow.line != 20 {
		t.Fatal("not on the sung line", a.lyricsNow.line)
	}
	// Left looking at the start of the song, with the line unchanged.
	a.lyricScroll.Y = 0
	a.lyricsNow.scrolled = time.Time{}
	frames(tt, 2*time.Second)
	back, ok := tt.Find("line 20")
	if !ok || back.Y < sung.Y-60 || back.Y > sung.Y+60 {
		t.Fatalf("it did not return: the line was at %v, now %v", sung.Y, back.Y)
	}
}
