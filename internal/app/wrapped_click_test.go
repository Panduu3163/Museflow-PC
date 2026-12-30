package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Looking round Wrapped must not start music: a press meant to turn the page or
// to see a name used to replace what was playing. Only a button that says Play
// plays.
func TestPressingTheWrappedPicturesPlaysNothing(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	a.openReplay()
	if !a.replay.open {
		t.Fatal(a.message)
	}
	tried := map[string]bool{}
	pictures := []string{"Songs in orbit", "Your artists", "Plays on each day", "Places of your top artists", "Every artist you played"}
	for n := range a.replay.cards {
		a.replay.chapter = n
		frames(tt, 3*time.Second)
		var found []string
		for _, text := range tt.Texts() {
			for _, start := range pictures {
				if strings.HasPrefix(text, start) {
					found = append(found, text)
				}
			}
		}
		// The rows of the brightest songs and the albums on the shelf.
		d := &a.replay.year
		if tt.HasText("The songs you went back to") {
			track, _ := a.track(d.top[0].id)
			found = append(found, track.Title)
		}
		if tt.HasText("Albums you kept opening") {
			found = append(found, d.albums[0].title)
		}
		for _, label := range found {
			r, ok := tt.Find(label)
			if !ok {
				continue
			}
			tried[label] = true
			for x := range 12 {
				for y := range 12 {
					a.replay.chapter = n
					tt.ClickAt(r.X+r.W*(float32(x)+0.5)/12, r.Y+r.H*(float32(y)+0.5)/12)
					if player.loaded {
						t.Fatalf("chapter %d: pressing %q started a song", n+1, label)
					}
				}
			}
		}
	}
	if len(tried) < 5 {
		t.Fatal("too few places were pressed", tried)
	}
}
