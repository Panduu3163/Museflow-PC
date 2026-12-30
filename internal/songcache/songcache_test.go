package songcache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, dir, name string, size int, age time.Duration) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestTheSongLeastLatelyPlayedGoesFirst(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "old.webm", 400, 3*time.Hour)
	put(t, dir, "mid.m4a", 400, 2*time.Hour)
	put(t, dir, "new.webm", 400, time.Hour)
	put(t, dir, "notes.txt", 5000, 9*time.Hour) // not its own
	put(t, dir, "cut-1.part", 10, time.Hour)
	c := Open(dir, 1300)
	if _, err := os.Stat(filepath.Join(dir, "cut-1.part")); err == nil {
		t.Fatal("a piece cut short was kept")
	}
	// Playing the oldest saves it.
	if path, ok := c.Get("old"); !ok || filepath.Base(path) != "old.webm" {
		t.Fatal(path, ok)
	}
	c.SetLimit(900)
	if !c.Has("old") || c.Has("mid") || !c.Has("new") {
		t.Fatal("the wrong song went")
	}
	if songs, bytes := c.Size(); songs != 2 || bytes != 800 {
		t.Fatal(songs, bytes)
	}
	c.SetLimit(0)
	if _, ok := c.Get("new"); ok || c.Has("new") {
		t.Fatal("off must hold nothing")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("another file was removed")
	}
}

func TestNamesThatLeadElsewhereFindNothing(t *testing.T) {
	c := Open(t.TempDir(), 100)
	for _, video := range []string{"", "..", `..\x`, "a/b"} {
		if _, ok := c.Get(video); ok {
			t.Error(video)
		}
	}
}
