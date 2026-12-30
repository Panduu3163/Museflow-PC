package app

import (
	"slices"
	"testing"

	"museflow/internal/ytm"
)

func TestTheHeroIsFilledWithRecommendations(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.tasteNow()
	own := slices.Clone(a.home_.featured)
	if len(own) == 0 || len(own) >= featuredCount {
		t.Fatalf("the fixture has %d songs of its own", len(own))
	}
	a.home_.picks.value = []ytm.Item{song("p1", "Picked", "x"), {Kind: ytm.Album, BrowseID: "al", Title: "An album"}}
	a.home_.more = nil
	a.feed.value = ytm.Page{}
	for i := range 2 * featuredCount {
		a.feed.value.Sections = append(a.feed.value.Sections, ytm.Section{Items: []ytm.Item{
			song("f"+itoa(i), "Feed "+itoa(i), "y"), song("p1", "Picked", "x"),
		}})
	}

	got := a.heroSongs()
	if len(got) != featuredCount || !slices.Equal(got[:len(own)], own) {
		t.Fatalf("%d songs, own first expected: %v", len(got), got)
	}
	if first, _ := a.track(got[len(own)]); first.Video != "p1" {
		t.Fatalf("what was picked comes first, got %q", first.Title)
	}
	seen := map[int]bool{}
	for _, id := range got {
		if _, ok := a.track(id); !ok || seen[id] {
			t.Fatal("a song is missing or repeated", id)
		}
		seen[id] = true
	}

	// Drawing again keeps what was learnt about a recommendation.
	id := got[len(own)]
	a.setSeconds(id, 123)
	a.heroSongs()
	if kept, _ := a.track(id); kept.Seconds != 123 {
		t.Fatal("its length was lost")
	}

	st := a.lib.Settings()
	st.Offline = true
	a.lib.SetSettings(st)
	if !slices.Equal(a.heroSongs(), own) {
		t.Fatal("staying off the internet, only the listener's own")
	}
}

func TestAnEmptyLibraryStillHasAHero(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.tasteNow()
	a.home_.featured, a.home_.more = nil, nil
	a.home_.picks.value = []ytm.Item{song("p1", "Picked", "x")}
	a.feed.value = ytm.Page{}
	if got := a.heroSongs(); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}
