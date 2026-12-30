package lyrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseTimedLines(t *testing.T) {
	l := Parse("\ufeff[ar:Someone]\r\n[offset:+500]\r\n[00:10.50]Second\r\n[00:02.00][00:20.00]<00:02.00>Chorus\r\n")
	if !l.Synced || len(l.Lines) != 3 {
		t.Fatalf("got %+v", l)
	}
	want := []Line{{At: 1.5, Text: "Chorus"}, {At: 10, Text: "Second"}, {At: 19.5, Text: "Chorus"}}
	for i, line := range l.Lines {
		if line.At != want[i].At || line.Text != want[i].Text {
			t.Fatalf("line %d is %+v, want %+v", i, line, want[i])
		}
	}
	for seconds, index := range map[float64]int{0: -1, 1.5: 0, 9.9: 0, 10: 1, 100: 2} {
		if got := l.At(seconds); got != index {
			t.Fatalf("At(%v) = %d, want %d", seconds, got, index)
		}
	}
}

func TestParsePlainTextAndSidecar(t *testing.T) {
	l := Parse("\nfirst\n\nsecond\n\n")
	if l.Synced || len(l.Lines) != 3 || l.At(5) != -1 {
		t.Fatalf("got %+v", l)
	}
	dir := t.TempDir()
	track := filepath.Join(dir, "song.mp3")
	if _, ok := Beside(track); ok {
		t.Fatal("there is no file yet")
	}
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:01.00]hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	found, ok := Beside(track)
	if !ok || found.Lines[0].Text != "hello" {
		t.Fatalf("got %+v", found)
	}
}
