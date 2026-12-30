package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The bar over the song list is lit as the page around it is, also while the
// page is still arriving: no edge shows where one ends and the other begins.
func TestTheListBarShowsNoPatchWhileThePageArrives(t *testing.T) {
	a, _ := fixtureApp(t, "")
	s := a.lib.Settings()
	s.Look.Still = false
	a.lib.SetSettings(s)
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 1100, 700)
	a.navigate(pageSearch)
	frames(tt, time.Second)
	a.navigate(pageLibrary)
	seen := 0
	for range 20 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
		play, ok := tt.Find("Play")
		if !ok {
			continue
		}
		seen++
		picture := tt.Image()
		// Just above the Play button, from the page's edge past it.
		y := int(play.Y) - 4
		for x := int(play.X) - 12; x < int(play.X)+220; x++ {
			r1, g1, b1, _ := picture.At(x, y).RGBA()
			r2, g2, b2, _ := picture.At(x+1, y).RGBA()
			for _, d := range []int{int(r1>>8) - int(r2>>8), int(g1>>8) - int(g2>>8), int(b1>>8) - int(b2>>8)} {
				if d > 2 || d < -2 {
					t.Fatalf("an edge of %d at %d,%d", d, x, y)
				}
			}
		}
	}
	if seen < 5 {
		t.Fatalf("the bar was looked at %d times", seen)
	}
}

// The window's buttons sit above the sheet, not across its corner.
func TestTheSheetStartsUnderTheWindowButtons(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1100, 700)
	a.navigate(pageLibrary)
	frames(tt, time.Second)
	before, ok := tt.Find("Add music")
	if !ok {
		t.Fatal("no header")
	}
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})
	frames(tt, time.Second)
	after, _ := tt.Find("Add music")
	if a.sheet.Y < 32 {
		t.Fatalf("the sheet starts at %v, behind the buttons", a.sheet.Y)
	}
	// The page itself stays about where it was.
	if after.Y < 32 || after.Y-before.Y > 16 {
		t.Fatalf("the header moved from %v to %v", before.Y, after.Y)
	}
}
