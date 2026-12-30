package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

func TestAFaultInTheScreenLeavesTheMusicPlaying(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	a.playList(a.lists.all, 0)
	frames(tt, time.Second)
	// A page whose data is missing breaks as it is drawn.
	a.navigate(pageStats)
	a.stats.list = nil
	frames(tt, time.Second)
	if a.fault == nil || !tt.HasText("MuseFlow hit a problem") {
		t.Fatal("the fault was not caught")
	}
	if !player.Playing() {
		t.Fatal("the music stopped")
	}
	click(t, tt, "Pause")
	if player.Playing() {
		t.Fatal("the song cannot be paused from there")
	}
	click(t, tt, "Back to Home")
	frames(tt, time.Second)
	if a.fault != nil || a.page != pageHome || tt.HasText("MuseFlow hit a problem") {
		t.Fatal("not back on Home")
	}
}

// Two albums of the same name by the same singer are two cards. The test
// screen refuses two elements under one key, which the app only logs.
func TestAlbumsOfOneNameAreToldApart(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.lib.Put(library.Track{Path: "a.mp3", Title: "One", Artist: "Band", Album: "Twice", AlbumID: "MPREa", Seconds: 100},
		library.Track{Path: "b.mp3", Title: "Two", Artist: "Band", Album: "Twice", AlbumID: "MPREb", Seconds: 100})
	a.refresh()
	tt := ui.NewTester(a.view, 1280, 1400)
	click(t, tt, "Library")
	a.tab = tabAlbums
	frames(tt, time.Second)
	if a.fault != nil {
		t.Fatal(a.fault.message)
	}
}
