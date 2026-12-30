package app

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"museflow/internal/library"

	"github.com/egoist/mygo/ui"
)

func TestTheTaskbarButtonsFollowThePlayer(t *testing.T) {
	a, player := fixtureApp(t, "")
	tips := func() (out []string) {
		for _, b := range a.thumbButtons(a.thumbNow()) {
			out = append(out, b.tip)
		}
		return out
	}
	press := func(i int) { a.thumbButtons(a.thumbNow())[i].press() }
	if got := tips(); got[1] != "Play" || got[3] != "Mute" || !a.thumbButtons(a.thumbNow())[0].disabled {
		t.Fatalf("before playing: %v", got)
	}
	press(1)
	if a.current == 0 || tips()[1] != "Pause" {
		t.Fatalf("play: %v", tips())
	}
	press(2)
	if a.index != 1 {
		t.Fatalf("next: %d", a.index)
	}
	press(0)
	if a.index != 0 {
		t.Fatalf("previous: %d", a.index)
	}
	press(1)
	press(3)
	if !player.paused || !a.muted || tips()[1] != "Play" || tips()[3] != "Unmute" {
		t.Fatalf("pause and mute: %v", tips())
	}
}

func TestTheTaskbarIconsAreDrawn(t *testing.T) {
	for _, name := range []string{"previous", "play", "pause", "next", "sound", "muted"} {
		data := thumbIcon(name)
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() != 32 {
			t.Fatalf("%s: %v", name, err)
		}
		white := 0
		for y := range 32 {
			for x := range 32 {
				if r, g, _, _ := img.At(x, y).RGBA(); r > 0xf000 && g > 0xf000 {
					white++
				}
			}
		}
		if white < 30 {
			t.Errorf("%s has no sign (%d)", name, white)
		}
		if out := os.Getenv("MUSEFLOW_SHOTS"); out != "" {
			os.WriteFile(filepath.Join(out, "thumb-"+name+".png"), data, 0o600)
		}
	}
}

// The window's buttons must stand out from the app, whatever Windows uses.
func TestTheWindowButtonsTakeTheAppsAppearance(t *testing.T) {
	a, _ := fixtureApp(t, "")
	check := func(app, buttons mygo.ThemeSource) {
		t.Helper()
		if got, over := a.themes(); got != app || over != buttons {
			t.Fatalf("got %q %q", got, over)
		}
	}
	check(mygo.ThemeDark, mygo.ThemeSystem)
	s := a.lib.Settings()
	s.Light, s.Look = true, library.Look{}
	a.lib.SetSettings(s)
	check(mygo.ThemeLight, mygo.ThemeSystem)
	a.fx.ambient = true
	check(mygo.ThemeLight, mygo.ThemeDark)
}

// Window buttons that have fallen behind the drawing let the pointer through to
// the app, which puts them back.
func TestThePointerInTheButtonsCornerBringsThemBack(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})
	tt.Move(600, 400)
	tt.Frame()
	if !a.chrome.raised.IsZero() {
		t.Fatal("only their corner counts")
	}
	tt.Move(1270, 10)
	tt.Frame()
	a.work.Wait()
	if a.chrome.raised.IsZero() {
		t.Fatal("the pointer in the corner did not bring them back")
	}
}
