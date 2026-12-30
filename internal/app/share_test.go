package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

// playlistNamed is the playlist of that name and the titles in it.
func playlistNamed(a *App, name string) (library.Playlist, []string) {
	for _, p := range a.lib.Playlists() {
		if p.Name == name {
			var titles []string
			for _, id := range p.Tracks {
				if t, ok := a.track(id); ok {
					titles = append(titles, t.Title)
				}
			}
			return p, titles
		}
	}
	return library.Playlist{}, nil
}

// A playlist copied as a code by one person is added by another, without the
// files that are only on the first one's PC.
func TestAPlaylistIsSharedAndAddedByItsCode(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	ids := a.addSongs([]ytm.Item{song("abcdefghij1", "Glass Harbour", "Halo Park"), song("abcdefghij2", "Low Tide", "Halo Park")})
	a.changed()
	list := a.lib.CreatePlaylist("Road trip")
	a.lib.AddToPlaylist(list, append(ids, a.lists.all[0])...)
	a.changed()
	a.page = pageLibrary
	a.openPlaylist(list)
	r.settle()
	r.click("Share")
	r.want("Share “Road trip”", "Copy a share code")
	picture(t, r.tt, "playlist-share")
	r.click("Copy a share code")
	sent := r.tt.Clipboard()
	if !strings.Contains(sent, "museflow-playlist:v1:") || !strings.Contains(sent, "2 songs") {
		t.Fatalf("copied %q", sent)
	}

	other, _, _ := onlineRig(t)
	other.a.page, other.a.tab = pageLibrary, tabPlaylists
	other.settle()
	other.click("Add music")
	other.click("From a link, share code or file")
	other.want("Add a playlist")
	other.tt.SetClipboard(sent)
	other.click("Paste")
	picture(t, other.tt, "playlist-add")
	other.click("Add")
	added, titles := playlistNamed(other.a, "Road trip")
	if added.ID == 0 || !slices.Equal(titles, []string{"Glass Harbour", "Low Tide"}) {
		t.Fatalf("added %v (%s)", titles, other.a.message)
	}
	// Adding the same code again does not make a second one.
	other.a.imports.link = sent
	other.a.importLink()
	other.settle()
	if n := len(other.a.lib.Playlists()); n != 1 {
		t.Fatalf("%d playlists", n)
	}
}

// An online playlist can be kept and its link passed on.
func TestAnOnlinePlaylistIsSavedAndShared(t *testing.T) {
	r, _, _ := onlineRig(t)
	r.a.openOnline(ytm.Item{Kind: ytm.Playlist, BrowseID: "VLPLsomething1234", Title: "Night Signals"})
	r.settle()
	picture(t, r.tt, "playlist-online")
	r.click("Share")
	if got := r.tt.Clipboard(); got != "https://music.youtube.com/playlist?list=PLsomething1234" {
		t.Fatalf("copied %q", got)
	}
	r.click("Save")
	_, titles := playlistNamed(r.a, "Night Signals")
	if len(titles) != 3 {
		t.Fatalf("saved %v", titles)
	}
	r.want("Update saved copy")
}

func TestLinksAndFilesMakePlaylists(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	// A link inside a message, as the phone app sends it.
	a.imports.link = "Night Signals\nhttps://music.youtube.com/playlist?list=PLsomething1234"
	a.importLink()
	r.settle()
	if _, titles := playlistNamed(a, "Night Signals"); len(titles) != 3 {
		t.Fatalf("from a message: %v (%s)", titles, a.message)
	}
	a.imports.link = "https://music.youtube.com/watch?v=dQw4w9WgXcQ&list=RDAMVMdQw4w9WgXcQ"
	a.importLink()
	r.settle()
	if _, titles := playlistNamed(a, "Mix: Itself"); len(titles) < 2 {
		t.Fatalf("from a mix: %v (%s)", titles, a.message)
	}
	file := filepath.Join(t.TempDir(), "Sunday_songs.csv")
	table := "\"Track URI\",\"Track Name\",\"Artist Name(s)\",\"Track Duration (ms)\"\n" +
		"x,Glass Harbour,\"Halo Park\",200000\nx,Low Tide,Halo Park,200000\n"
	if err := os.WriteFile(file, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(file)
	r.settle()
	if _, titles := playlistNamed(a, "Sunday songs"); !slices.Equal(titles, []string{"Glass Harbour", "Low Tide"}) {
		t.Fatalf("from a file: %v (%s %s)", titles, a.message, a.imports.problem)
	}
}

// Songs that cannot be found are named in what is said after an import: the
// playlist that opens does not show them.
func TestAnImportSaysWhatItLeftOut(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	add := func(name, rows string) string {
		file := filepath.Join(t.TempDir(), name+".csv")
		if err := os.WriteFile(file, []byte("Title,Artist\n"+rows), 0o600); err != nil {
			t.Fatal(err)
		}
		a.openFile(file)
		r.settle()
		return a.message
	}
	got := add("Some", "Glass Harbour,Halo Park\nNo Such Song,Nobody\nNor This One,Nobody\n")
	if got != "Added “Some”, 1 song. 2 songs to check, under Bring your music" {
		t.Fatalf("said %q", got)
	}
	if got = add("All", "Low Tide,Halo Park\n"); got != "Added “All”, 1 song" {
		t.Fatalf("with nothing left out it said %q", got)
	}
	if got := leftOut("Imported “x”, 2 songs", 1); got != "Imported “x”, 2 songs. 1 song was not found on YouTube Music" {
		t.Fatalf("said %q", got)
	}
}
