package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	audio "museflow/internal/player"
)

func TestTheOutputIsChosenAndRemembered(t *testing.T) {
	a, _ := fixtureApp(t, "")
	// Run here: this app has no window thread to hand the result back to.
	a.spawn = func(fn func()) { fn() }
	list := []audio.Output{{ID: "spk", Name: "Speakers", Default: true}, {ID: "ear", Name: "Headphones"}}
	var used []string
	a.outputs.list = func() ([]audio.Output, error) { return list, nil }
	a.outputs.use = func(id string) { used = append(used, id) }
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 1280, 900)
	a.openPlayer()
	frames(tt, time.Second)
	click(t, tt, "Play on: Windows default")
	if err := tt.ChooseMenuItem("Headphones"); err != nil {
		t.Fatal(err, tt.Menu())
	}
	frames(tt, time.Second)
	if s := a.lib.Settings(); s.Output != "ear" || s.OutputName != "Headphones" || !slices.Equal(used, []string{"ear"}) {
		t.Fatal(s.Output, s.OutputName, used)
	}
	// Unplugged, it is still the choice, and said to be away.
	list = list[:1]
	a.outputsNow()
	frames(tt, time.Second)
	if name := a.outputName(a.outputs.seen); name != "Headphones (off)" {
		t.Fatal(name)
	}
	click(t, tt, "Play on: Headphones (off)")
	if err := tt.ChooseMenuItem(defaultOutput); err != nil {
		t.Fatal(err, tt.Menu())
	}
	if a.lib.Settings().Output != "" || used[len(used)-1] != "" {
		t.Fatal("not back on the default")
	}
}

func TestTheQueueAndTheFullPlayerHaveTheSongMenu(t *testing.T) {
	a, _ := fixtureApp(t, "")
	var copied string
	a.imports.copy = func(text string) { copied = text }
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 1280, 900)
	a.openPlayer()
	a.panelQueue = true
	frames(tt, time.Second)
	next, _ := a.track(a.queue[1])
	click(t, tt, "Queue options for "+next.Title)
	for _, want := range []string{"Remove from queue", "Add to playlist", "Go to artist", "Copy", "Dislike"} {
		if !slices.Contains(tt.Menu(), want) {
			t.Fatalf("the queue's menu has no %q: %v", want, tt.Menu())
		}
	}
	if err := tt.ChooseMenuItem("Copy", "Title"); err != nil || copied != next.Title {
		t.Fatal(copied, err)
	}
	now, _ := a.track(a.current)
	click(t, tt, "More for "+now.Title)
	if !slices.Contains(tt.Menu(), "Playback details") {
		t.Fatal(tt.Menu())
	}
	if err := tt.ChooseMenuItem("Copy", "File location"); err != nil || copied != now.Path {
		t.Fatal(copied, err)
	}
}
