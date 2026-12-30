package library

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveReopenAndKeepUserData(t *testing.T) {
	file := filepath.Join(t.TempDir(), "library.json")
	l, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	l.Put(Track{Path: `C:\m\a.mp3`, Title: "A"})
	id := l.Tracks()[0].ID
	l.ToggleLike(id)
	l.RecordPlay(id, time.Unix(100, 0))
	// A rescan of a changed file must not lose the like or the play count.
	l.Put(Track{Path: `C:\M\A.mp3`, Title: "A (remaster)"})
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	got := again.Tracks()
	if len(got) != 1 || !got[0].Liked || got[0].Plays != 1 || got[0].Title != "A (remaster)" {
		t.Fatalf("reopened %+v", got)
	}
}

func TestDamagedFileIsSetAside(t *testing.T) {
	file := filepath.Join(t.TempDir(), "library.json")
	if err := os.WriteFile(file, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(file)
	if err == nil || len(l.Tracks()) != 0 {
		t.Fatal("want an error and an empty, usable library")
	}
	if _, err := os.Stat(file + ".damaged"); err != nil {
		t.Fatal("the damaged file must be kept")
	}
}

func TestScanReadsTagsAndSparesAnUnpluggedFolder(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	root := t.TempDir()
	music := filepath.Join(root, "music")
	if err := os.MkdirAll(music, 0o700); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(music, "one.mp3")
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration=2",
		"-metadata", "title=Morning", "-metadata", "artist=Sundial", "-metadata", "album=Small Worlds", song)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	l, _ := Open(filepath.Join(root, "library.json"))
	l.AddFolder(music)
	result, err := l.Scan(context.Background(), ffprobe, nil)
	if err != nil || result.Added != 1 {
		t.Fatalf("scan %+v %v", result, err)
	}
	got := l.Tracks()[0]
	if got.Title != "Morning" || got.Artist != "Sundial" || got.Album != "Small Worlds" || got.Seconds < 1.9 {
		t.Fatalf("tags %+v", got)
	}

	if err := os.Rename(music, music+"-unplugged"); err != nil {
		t.Fatal(err)
	}
	if result, err = l.Scan(context.Background(), ffprobe, nil); err != nil || result.Removed != 0 || len(l.Tracks()) != 1 {
		t.Fatalf("a missing folder must not remove tracks: %+v %v", result, err)
	}
	if err := os.Rename(music+"-unplugged", music); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(song); err != nil {
		t.Fatal(err)
	}
	if result, err = l.Scan(context.Background(), ffprobe, nil); err != nil || result.Removed != 1 {
		t.Fatalf("a deleted file must be forgotten: %+v %v", result, err)
	}
}

// An artist brought from the phone's account view must open for anyone.
func TestArtistIdsAreThePublicPage(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	l.data.Artists = []Artist{{ID: "MPLAUCabc", Name: "Aks"}} // as an earlier restore stored it
	if got := l.Artists(); len(got) != 1 || got[0].ID != "UCabc" {
		t.Fatalf("got %+v", got)
	}
	if n := l.Follow(Artist{ID: "UCabc", Name: "Aks"}, Artist{ID: "MPLAUCdef", Name: "Ben"}); n != 1 {
		t.Fatalf("added %d", n)
	}
	l.Unfollow("UCabc")
	if got := l.Artists(); len(got) != 1 || got[0].ID != "UCdef" {
		t.Fatalf("got %+v", got)
	}
}
