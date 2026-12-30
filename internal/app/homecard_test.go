package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTheHomeCardCanBeRemoved(t *testing.T) {
	a, _ := fixtureApp(t, "")
	// Outside Wrapped's season, when its banner does not stand in the card's place.
	a.today = func() time.Time { return time.Date(2027, time.June, 1, 12, 0, 0, 0, time.Local) }
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if !tt.HasText("Shuffle my music") {
		t.Fatal("no card to remove", tt.Texts())
	}
	click(t, tt, "Remove this card")
	tt.Frame()
	if tt.HasText("Shuffle my music") || !a.lib.Settings().NoHomeCard {
		t.Fatal("the card stayed")
	}
	a.navigate(pageSettings)
	a.settingsQuery = "greeting card"
	tt.Frame()
	click(t, tt, "Greeting card")
	a.settingsQuery = ""
	a.navigate(pageHome)
	tt.Frame()
	if !tt.HasText("Shuffle my music") {
		t.Fatal("settings did not bring it back")
	}
}

func TestLikingASongLeavesTheDaysOrderAlone(t *testing.T) {
	ids := []int{}
	for i := range 100 {
		ids = append(ids, i+1)
	}
	before := daily(ids, 364, 1)
	if slices.Equal(before, ids) || slices.Equal(before, daily(ids, 365, 1)) {
		t.Fatal("it does not shuffle by the day")
	}
	// One more song liked, then one unliked: the rest keep their order.
	more := daily(append(slices.Clone(ids), 500), 364, 1)
	if got := slices.DeleteFunc(more, func(id int) bool { return id == 500 }); !slices.Equal(got, before) {
		t.Fatal("liking a song reordered the others")
	}
	gone := before[2]
	less := daily(slices.DeleteFunc(slices.Clone(ids), func(id int) bool { return id == gone }), 364, 1)
	if !slices.Equal(less, slices.DeleteFunc(slices.Clone(before), func(id int) bool { return id == gone })) {
		t.Fatal("unliking a song reordered the others")
	}
}
