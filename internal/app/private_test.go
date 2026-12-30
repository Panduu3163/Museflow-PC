package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAPrivateSessionRemembersNothing(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.setPrivate(true)
	plays, _ := a.lib.HistoryInfo()
	online := a.songID(song("p1", "Quietly", "Ferns"))
	local := a.lists.all[2]
	before, _ := a.track(local)
	tracks := len(a.lib.Tracks())

	a.playList([]int{local}, 0)
	a.ticked = time.Now()
	a.tick()
	got, _ := a.track(local)
	if n, _ := a.lib.HistoryInfo(); n != plays || got.Plays != before.Plays || !got.LastPlayed.Equal(before.LastPlayed) {
		t.Fatalf("a play was remembered: %d plays, the song %d times", n-plays, got.Plays-before.Plays)
	}
	a.playList([]int{online}, 0)
	if len(a.lib.Tracks()) != tracks {
		t.Fatal("an online song joined the library by being played")
	}

	// The rail says so, and ends it.
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	click(t, tt, "Private session is on; end it")
	tt.Frame()
	if a.lib.Settings().Private {
		t.Fatal("it did not end")
	}
	a.playList([]int{local}, 0)
	if n, _ := a.lib.HistoryInfo(); n != plays+1 {
		t.Fatal("after it, plays must be remembered again")
	}
}
