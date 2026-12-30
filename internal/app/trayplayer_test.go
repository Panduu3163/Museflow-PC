package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheTrayPlayerPlaysAndShowsWhatFollows(t *testing.T) {
	a, player := fixtureApp(t, "")
	opened := 0
	a.tray.back = func() { opened++ }
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.trayView, trayWidth, trayHeight)
	frames(tt, time.Second)
	click(t, tt, "Pause")
	if player.Playing() {
		t.Fatal("not paused")
	}
	if _, ok := tt.Find("Volume"); !ok {
		t.Fatal("no volume")
	}
	next, _ := a.track(a.queue[1])
	click(t, tt, next.Title)
	if a.index != 1 {
		t.Fatal("the row did not play", a.index)
	}
	click(t, tt, "Lyrics")
	frames(tt, time.Second)
	if !tt.HasText("No lyrics for this song.") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "Open MuseFlow")
	if opened != 1 {
		t.Fatal("did not open the app")
	}
}
