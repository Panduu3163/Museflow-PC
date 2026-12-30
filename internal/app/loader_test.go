package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheMarkFillsWhileThingsAreOnTheirWay(t *testing.T) {
	last := float32(0)
	for i := range 101 {
		now := filled(float32(i) / 100)
		if now < last-0.001 || now > 1.001 {
			t.Fatalf("at %d%% the fill is %v after %v", i, now, last)
		}
		last = now
	}
	if filled(0) > 0.01 || filled(1) < 0.99 {
		t.Fatal("it does not run from empty to full")
	}
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	// A quick song does not flash the mark on the play button.
	a.loading = a.current
	if a.songOnItsWay() {
		t.Fatal("shown at once")
	}
	a.fx.loading = time.Now().Add(-time.Second)
	if !a.songOnItsWay() {
		t.Fatal("not shown for a long wait")
	}
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Stop loading")
	if a.loading != 0 || a.songOnItsWay() {
		t.Fatal("the button no longer stops the loading")
	}
}
