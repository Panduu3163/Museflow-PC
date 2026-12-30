package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAmbientModeTurnsTheVolumeAndHoldsTheScreenOn(t *testing.T) {
	a, player := fixtureApp(t, "")
	held, released := 0, 0
	a.keepAwake = func(string) func() {
		held++
		return func() { released++ }
	}
	tt := ui.NewTester(a.view, 1280, 720)
	a.playList(a.lists.all, 0)
	a.setVolume(0.5)
	a.openAmbient()
	frames(tt, time.Second)
	if held != 1 || released != 0 {
		t.Fatal("the screen is not held on", held, released)
	}
	// The wheel turns the volume anywhere on the screen.
	tt.Wheel(200, 200, 0, -99)
	tt.Frame()
	if a.volume <= 0.5 {
		t.Fatal("the wheel did nothing", a.volume)
	}
	click(t, tt, "Mute")
	if !a.muted {
		t.Fatal("not muted")
	}
	// Paused, the display may sleep.
	player.SetPaused(true)
	tt.Frame()
	if released != 1 {
		t.Fatal("still holding the screen on")
	}
	player.SetPaused(false)
	tt.Frame()
	click(t, tt, "Leave ambient mode")
	frames(tt, time.Second)
	if held != 2 || released != 2 || a.fx.ambient {
		t.Fatal("left ambient mode holding the screen", held, released)
	}
}

// The window's own handling of Esc runs before ambient mode is drawn, and used
// to take the key and close the player underneath instead.
func TestEscapeLeavesAmbientModeAndNothingElse(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 720)
	a.playList(a.lists.all, 0)
	a.openPlayer()
	frames(tt, time.Second)
	for _, full := range []bool{false, true} {
		if full {
			a.toggleFullScreen()
		}
		a.openAmbient()
		frames(tt, time.Second)
		tt.Key(0, ui.KeyEscape)
		frames(tt, time.Second)
		if a.fx.ambient {
			t.Fatal("still in ambient mode, full screen:", full)
		}
		if !a.now.open || a.now.closing || a.fx.fullScreen != full {
			t.Fatal("Esc did more than leave ambient mode, full screen:", full)
		}
	}
	// The next press goes on as before: out of full screen, then the player.
	tt.Key(0, ui.KeyEscape)
	if a.fx.fullScreen || !a.now.open {
		t.Fatal("full screen was not left first")
	}
	tt.Key(0, ui.KeyEscape)
	frames(tt, time.Second)
	if a.now.open {
		t.Fatal("the player did not close")
	}
}
