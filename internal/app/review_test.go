package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/imports"
	"museflow/internal/ytm"
)

// unsure finds one wanted song for certain and only near ones of the others.
type unsure struct {
	*catalogue
	asked *atomic.Int32
}

func (u unsure) Search(_ context.Context, query string, _ ytm.Filter) ([]ytm.Section, error) {
	u.asked.Add(1)
	item := func(id, title, artist string) []ytm.Section {
		it := song(id, title, artist)
		it.Seconds = 200
		return []ytm.Section{{Items: []ytm.Item{it}}}
	}
	switch {
	case strings.HasPrefix(query, "Certain"):
		return item("c1", "Certain", "Ferns"), nil
	case strings.HasPrefix(query, "Spelled"):
		return item("s1", "Spelled Otherwise - Again", "Ferns"), nil
	case strings.HasPrefix(query, "Covered"):
		return item("v1", "Covered", "Somebody Else"), nil
	}
	return nil, nil
}

func imported(t *testing.T) (*App, *atomic.Int32) {
	t.Helper()
	a, _ := fixtureApp(t, "")
	asked := new(atomic.Int32)
	a.yt = unsure{&catalogue{}, asked}
	a.spawn = func(fn func()) { fn() }
	a.review.file = filepath.Join(t.TempDir(), "review.json")
	return a, asked
}

func wanted() imports.List {
	track := func(title string) imports.Track {
		return imports.Track{Title: title, Artists: []string{"Ferns"}, Seconds: 200}
	}
	return imports.List{Name: "Road", Source: "csv:road",
		Tracks: []imports.Track{track("Certain"), track("Spelled Otherwise"), track("Covered"), track("Missing")}}
}

func fetchList(t *testing.T, a *App, list imports.List) {
	t.Helper()
	if !a.fetchInto("Reading", false, func(ctx context.Context, report progress) (func() string, error) {
		return a.playlistOf(ctx, report, list, 0, "")
	}) {
		t.Fatal("busy")
	}
	a.work.Wait()
}

func songsOf(a *App, source string) []string {
	var out []string
	for _, p := range a.lib.Playlists() {
		if p.Source == source {
			for _, id := range p.Tracks {
				track, _ := a.track(id)
				out = append(out, track.Video)
			}
		}
	}
	return out
}

func TestSongsAnImportIsNotSureOfAreChecked(t *testing.T) {
	a, asked := imported(t)
	fetchList(t, a, wanted())
	if got := songsOf(a, "csv:road"); len(got) != 1 || got[0] != "c1" {
		t.Fatalf("added by itself: %v (%s)", got, a.message)
	}
	waiting := a.review.waiting()
	if len(waiting) != 3 || !strings.Contains(a.message, "3 songs to check") {
		t.Fatalf("waiting %d, said %q", len(waiting), a.message)
	}
	kinds := map[string]int{}
	for _, item := range waiting {
		kinds[item.Want.Title] = item.kind()
	}
	if kinds["Spelled Otherwise"] != reviewGood || kinds["Covered"] != reviewUnsure || kinds["Missing"] != reviewNone {
		t.Fatalf("sorted as %v", kinds)
	}

	tt := ui.NewTester(a.view, 1280, 820)
	a.openReview()
	tt.Frame()
	click(t, tt, "Add all 1 good match")
	tt.Frame()
	if got := songsOf(a, "csv:road"); len(got) != 2 || got[1] != "s1" {
		t.Fatalf("after the good ones: %v", got)
	}
	click(t, tt, "Check Covered")
	tt.Frame()
	click(t, tt, "Skip this song")
	tt.Frame()
	if len(a.review.waiting()) != 1 {
		t.Fatal("skipping left it", a.review.waiting())
	}

	// Fetched again, what was chosen is kept, what was skipped stays out, and
	// neither is searched for: only the certain one and the missing one are.
	asked.Store(0)
	fetchList(t, a, wanted())
	if got := songsOf(a, "csv:road"); len(got) != 2 || asked.Load() != 2 || len(a.review.waiting()) != 1 {
		t.Fatalf("again: %v, %d searches, %d waiting", got, asked.Load(), len(a.review.waiting()))
	}
}

func TestListeningBeforeChoosingIsNotRemembered(t *testing.T) {
	a, _ := imported(t)
	player := a.player.(*silent)
	fetchList(t, a, wanted())
	a.playList(a.lists.all, 1)
	player.at = 42 * time.Second
	queue, current := len(a.queue), a.current
	a.player.SetPaused(true)
	plays, _ := a.lib.HistoryInfo()
	tracks := len(a.lib.Tracks())

	tt := ui.NewTester(a.view, 1280, 820)
	a.openReview()
	a.review.shown = reviewUnsure
	tt.Frame()
	click(t, tt, "Check Covered")
	tt.Frame()
	click(t, tt, "Listen to Covered")
	a.work.Wait()
	tt.Frame()
	if !a.review.preview.on {
		t.Fatal("it is not being tried")
	}
	a.ticked = time.Now()
	a.tick()
	if got, _ := a.lib.HistoryInfo(); got != plays || len(a.lib.Tracks()) != tracks {
		t.Fatal("trying a song was remembered")
	}
	click(t, tt, "Back to import")
	tt.Frame()
	if a.review.preview.on || len(a.queue) != queue || a.current != current || a.player.Playing() || a.resume < 41 {
		t.Fatalf("the queue did not come back: %d songs, song %d, at %v; trying %v, page open %v", len(a.queue), a.current, a.resume, a.review.preview.on, a.review.open)
	}
}
