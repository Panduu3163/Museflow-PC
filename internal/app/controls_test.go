package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheWheelTurnsTheVolumeByHowFarItMoves(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playIndex(0)
	a.playList(a.lists.all, 0)
	a.openPlayer()
	tt := ui.NewTester(a.view, 1280, 820)
	frames(tt, time.Second)
	at, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("no volume slider")
	}
	x, y := at.X+at.W/2, at.Y+at.H/2
	a.setVolume(0.5)
	tt.Wheel(x, y, 0, wheelNotch)
	if math.Abs(a.volume-0.45) > 0.001 {
		t.Fatalf("a notch down gave %v", a.volume)
	}
	// A touchpad's small move counts for little, not for a whole notch.
	tt.Wheel(x, y, 0, -wheelNotch/10)
	if math.Abs(a.volume-0.455) > 0.001 {
		t.Fatalf("a small move gave %v", a.volume)
	}
	// Pressing the track sets the volume to that place.
	tt.Press(at.X+8+(at.W-16)*0.25, y)
	tt.Release(at.X+8+(at.W-16)*0.25, y)
	tt.Frame()
	if math.Abs(a.volume-0.25) > 0.02 {
		t.Fatalf("a press a quarter along gave %v", a.volume)
	}
}

func TestAnOldVolumeSoundsTheSame(t *testing.T) {
	a, _ := fixtureApp(t, "")
	st := a.lib.Settings()
	st.Volume, st.VolumeCurve = 0.216, false
	a.lib.SetSettings(st)
	again := newApp(a.lib, a.art, &silent{})
	if math.Abs(again.volume-0.6) > 0.001 || !a.lib.Settings().VolumeCurve {
		t.Fatalf("volume %v", again.volume)
	}
	// Once moved over, it is left as it is.
	if third := newApp(a.lib, a.art, &silent{}); math.Abs(third.volume-0.6) > 0.001 {
		t.Fatalf("moved twice: %v", third.volume)
	}
}

func TestThePlayerKeepsItsControlsOffTheBottomEdge(t *testing.T) {
	for _, size := range [][2]int{{1264, 811}, {1280, 820}, {940, 600}} {
		a, _ := fixtureApp(t, "")
		a.playList(a.lists.all, 0)
		a.openPlayer()
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})
		frames(tt, time.Second)
		at, ok := tt.Find("Volume")
		if !ok {
			t.Fatal("no volume slider")
		}
		if room := float32(size[1]) - (at.Y + at.H); room < 24 {
			t.Fatalf("at %v only %v below the volume", size, room)
		}
	}
}

func TestSettingsAreFoundAndSwitchedByTheirRows(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 1100) // tall enough for the last row on every system
	click(t, tt, "Settings")
	tt.Frame()
	a.settingsTab = "Desktop"
	tt.Frame()
	click(t, tt, "Keep playing in the tray")
	if !a.lib.Settings().CloseToTray {
		t.Fatal("pressing the row did not switch it on")
	}
	click(t, tt, "Keep playing in the tray switch")
	if a.lib.Settings().CloseToTray {
		t.Fatal("pressing the switch did not switch it off, once")
	}
	click(t, tt, "Find a setting")
	tt.Type("lyrics cent")
	tt.Frame()
	if !tt.HasText("Centre the lyrics") || tt.HasText("Keep playing in the tray") {
		t.Fatal("the search did not narrow the settings")
	}
	tt.Type("zzz")
	tt.Frame()
	if tt.HasText("Centre the lyrics") {
		t.Fatal("nothing should match")
	}
}
