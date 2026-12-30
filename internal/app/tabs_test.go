package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func top(t *testing.T, tt *ui.Tester, text string) float32 {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("missing %q", text)
	}
	return r.Y
}

// Choosing a library tab changes what is under the tabs and nothing above it:
// the tabs stay put on the first frame, while the rows arrive and after.
func TestTheLibraryTabsStayPut(t *testing.T) {
	a, _ := fixtureApp(t, "")
	st := a.lib.Settings()
	st.Look.Still = false
	a.lib.SetSettings(st)
	a.lib.CreatePlaylist("Empty one")
	a.changed()
	tt := ui.NewTester(a.view, 1280, 820)
	a.navigate(pageLibrary)
	frames(tt, time.Second)
	check := func(how string) {
		t.Helper()
		want := top(t, tt, "Playlists")
		tiles := top(t, tt, "songs you love")
		for _, name := range []string{"Albums", "Artists", "Liked", "Recent", "Top", "Playlists", "Downloads", "Following", "Songs"} {
			click(t, tt, name)
			for _, wait := range []time.Duration{0, 50 * time.Millisecond, 100 * time.Millisecond, 500 * time.Millisecond} {
				frames(tt, wait)
				tt.Frame()
				if got := top(t, tt, "Playlists"); math.Abs(float64(got-want)) > 0.5 {
					t.Fatalf("%s: the tabs moved from %v to %v on %s after %v", how, want, got, name, wait)
				}
				if r, ok := tt.Find("songs you love"); ok && math.Abs(float64(r.Y-tiles)) > 0.5 {
					t.Fatalf("%s: the tiles moved on %s", how, name)
				}
			}
		}
	}
	check("at the top")
	picture(t, tt, "tabs-top")
	// Scrolled so that the tabs are near the top, they stay there too.
	tt.Scroll(640, 500, 0, 150)
	frames(tt, time.Second)
	check("scrolled")
	picture(t, tt, "tabs-scrolled")
}

// The two ways of adding are behind Add music.
func TestAddMusicOffersBothWays(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	a.navigate(pageLibrary)
	tt.Frame()
	if tt.HasText("Add playlist") {
		t.Fatal("the separate button is still there")
	}
	click(t, tt, "Add music")
	frames(tt, time.Second)
	has(t, tt, "From this PC: a music folder", "From a link, share code or file")
	picture(t, tt, "add-music-menu")
	click(t, tt, "From a link, share code or file")
	frames(tt, time.Second)
	has(t, tt, "Add a playlist")
}
