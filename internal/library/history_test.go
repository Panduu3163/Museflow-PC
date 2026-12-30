package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryAndBackup(t *testing.T) {
	dir := t.TempDir()
	l, _ := Open(filepath.Join(dir, "library.json"))
	l.Put(Track{Path: `C:\a.mp3`, Title: "A"}, Track{Path: `C:\b.mp3`, Title: "B"})
	now := time.Now()
	l.RecordPlay(1, now)
	l.AddListened(1, 30)
	l.AddListened(2, 99) // not the latest play
	l.RecordPlay(2, now.Add(time.Minute))
	l.AddListened(2, 12)
	if h := l.History(); len(h) != 2 || h[0].Seconds != 30 || h[1].Seconds != 12 {
		t.Fatalf("history is %+v", h)
	}
	backup := filepath.Join(dir, "backup.json")
	l.ToggleLike(2)
	if err := l.Export(backup); err != nil {
		t.Fatal(err)
	}
	l.ClearHistory()
	l.ToggleLike(2)
	if len(l.History()) != 0 || l.Tracks()[0].Plays != 0 {
		t.Fatal("clearing left plays behind")
	}
	if err := l.Restore(backup); err != nil {
		t.Fatal(err)
	}
	if got := l.Tracks(); !got[1].Liked || got[0].Plays != 1 || len(l.History()) != 2 {
		t.Fatalf("restored %+v", got)
	}
	bad := filepath.Join(dir, "bad.json")
	for _, content := range []string{"not json", `{"version":2,"nextId":5}`, `{"version":1,"nextId":1,"tracks":[{"id":7,"path":"x"}]}`} {
		os.WriteFile(bad, []byte(content), 0o600)
		if err := l.Restore(bad); err == nil {
			t.Fatalf("restored %q", content)
		}
	}
	if len(l.Tracks()) != 2 {
		t.Fatal("a refused backup must change nothing")
	}
}
