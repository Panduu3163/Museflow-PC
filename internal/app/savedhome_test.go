package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHomeOfTheLastRunIsShownAtOnce(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.homeFile = filepath.Join(t.TempDir(), "home.json")
	a.needHome()
	r.settle()
	if len(a.feed.value.Sections) == 0 {
		t.Fatal("no home to save")
	}
	title := a.feed.value.Sections[0].Title
	a.saveHome()
	r.settle()

	// The next start: nothing has been asked yet, and it is there.
	next, _, _ := onlineRig(t)
	b := next.a
	b.homeFile = a.homeFile
	b.feed.value.Sections = nil
	b.showSavedHome()
	if len(b.feed.value.Sections) == 0 || b.feed.value.Sections[0].Title != title || b.feed.busy {
		t.Fatal("not shown", b.feed.value.Sections)
	}
	// It stays while the new one is on its way.
	b.feed.started = false
	b.feed.busy = true
	next.tt.Frame()
	if !next.tt.HasText(title) {
		t.Fatal("hidden behind placeholders")
	}
	// Another account's rows are not shown.
	b.feed.value.Sections = nil
	b.account.signed = true
	b.showSavedHome()
	if len(b.feed.value.Sections) != 0 {
		t.Fatal("shown to someone else")
	}
}

func TestSigningOutForgetsTheSavedHome(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.homeFile = filepath.Join(t.TempDir(), "home.json")
	a.needHome()
	r.settle()
	a.saveHome()
	r.settle()
	if _, err := os.Stat(a.homeFile); err != nil {
		t.Fatal("nothing saved", err)
	}
	a.forgetSession()
	if _, err := os.Stat(a.homeFile); err == nil {
		t.Fatal("still on disk")
	}
}
