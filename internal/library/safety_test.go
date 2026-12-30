package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestALibraryThatCannotBeReadIsNeverOverwritten(t *testing.T) {
	// A folder where the file should be cannot be read, and is not missing.
	file := filepath.Join(t.TempDir(), "library.json")
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := Open(file)
	if err == nil {
		t.Fatal("no complaint")
	}
	l.Put(Track{Path: "a.mp3", Title: "A"})
	if l.Save() == nil {
		t.Fatal("saved over a library that was not read")
	}
}

func TestADamagedLibraryComesBackFromItsSpare(t *testing.T) {
	file := filepath.Join(t.TempDir(), "library.json")
	l, _ := Open(file)
	l.Put(Track{Path: "a.mp3", Title: "Kept"})
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file); err != nil { // a good start makes the spare
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(file)
	if err == nil || len(l.Tracks()) != 1 || l.Tracks()[0].Title != "Kept" {
		t.Fatal(err, l.Tracks())
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
}
