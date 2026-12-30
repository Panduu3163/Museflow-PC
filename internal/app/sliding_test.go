package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

func TestALongNameRestsThenSlidesAllTheWayRound(t *testing.T) {
	const loop = 320 // ten seconds of sliding
	for _, c := range []struct {
		run    time.Duration
		offset float32
		rests  bool
	}{
		{0, 0, true}, {999 * time.Millisecond, 0, true}, {2 * time.Second, 32, false},
		{10900 * time.Millisecond, 316.8, false}, {11 * time.Second, 0, true}, {13 * time.Second, 32, false},
	} {
		offset, resting := slideAt(c.run, loop)
		if offset < c.offset-0.1 || offset > c.offset+0.1 || (resting > 0) != c.rests {
			t.Errorf("after %v: slid %v, resting %v", c.run, offset, resting)
		}
	}
}

// Only a name too long for its place slides; it is painted by itself, so the
// screen is not built again for it.
func TestOnlyANameThatDoesNotFitSlides(t *testing.T) {
	a, _ := fixtureApp(t, "")
	long := strings.Repeat("Dhushor Shomoy the whole long name ", 6)
	for i, title := range []string{long, "Qo"} {
		a.lib.Put(library.Track{Path: a.lib.Tracks()[0].Path + itoa(i) + ".mp3", Title: title, Artist: "G Series", Seconds: 100, Added: time.Now()})
	}
	a.refresh()
	play := func(title string) {
		for _, track := range a.lib.Tracks() {
			if track.Title == title {
				a.playList([]int{track.ID}, 0)
			}
		}
	}
	st := a.lib.Settings()
	st.Look.Still = false
	a.lib.SetSettings(st)
	tt := ui.NewTester(a.view, 1280, 820)
	a.navigate(pageSettings)
	show := func() {
		frames(tt, time.Second)
		tt.Image()
	}
	play(long)
	show()
	if state := a.slides["bar-name"]; state == nil || !state.slid {
		t.Fatal("a long name does not slide", state)
	}
	play("Qo")
	show()
	if state := a.slides["bar-name"]; state.name != "Qo" || state.slid {
		t.Fatalf("a short name slides: %+v", state)
	}
	// With motion turned down it is only cut off.
	st.Look.Still = true
	a.lib.SetSettings(st)
	a.slides = nil
	play(long)
	show()
	if len(a.slides) != 0 {
		t.Fatal("it slides although motion is off")
	}
}
