package library

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestPlaylistsKeepTheirOrderThroughAFile(t *testing.T) {
	dir := t.TempDir()
	music := filepath.Join(dir, "music")
	l, err := Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	l.AddFolder(music)
	l.Put(
		Track{Path: filepath.Join(music, "a.mp3"), Title: "A", Artist: "x", Seconds: 10},
		Track{Path: filepath.Join(music, "b.mp3"), Title: "B", Artist: "x", Seconds: 20},
		Track{Path: filepath.Join(music, "c.mp3"), Title: "C", Artist: "x", Seconds: 30},
	)
	if l.CreatePlaylist("   ") != 0 {
		t.Fatal("a blank name must not make a playlist")
	}
	id := l.CreatePlaylist(" Road ")
	if n := l.AddToPlaylist(id, 1, 2, 3, 2); n != 3 {
		t.Fatalf("added %d, want 3", n)
	}
	l.MoveInPlaylist(id, 3, -5)
	l.RemoveFromPlaylist(id, 2)
	if got := l.Playlists()[0]; got.Name != "Road" || !slices.Equal(got.Tracks, []int{3, 1}) {
		t.Fatalf("playlist is %+v", got)
	}

	file := filepath.Join(dir, "Trip.m3u8")
	if err := l.ExportM3U(id, file); err != nil {
		t.Fatal(err)
	}
	imported, found, missing, err := l.ImportM3U(file)
	if err != nil || found != 2 || missing != 0 || imported == id {
		t.Fatalf("import: id %d found %d missing %d: %v", imported, found, missing, err)
	}
	if got := l.Playlists()[1]; got.Name != "Trip" || !slices.Equal(got.Tracks, []int{3, 1}) {
		t.Fatalf("imported playlist is %+v", got)
	}

	l.DeletePlaylist(id)
	if len(l.Playlists()) != 1 {
		t.Fatal("the playlist was not deleted")
	}
	if n := l.RemoveFolder(music); n != 3 || len(l.Folders()) != 0 || len(l.Tracks()) != 0 {
		t.Fatalf("removing the folder forgot %d songs", n)
	}
}
