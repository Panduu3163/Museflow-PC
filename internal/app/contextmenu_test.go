package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

func rightClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.RightClick(label); err != nil {
		t.Fatalf("right-click %q: %v", label, err)
	}
	frames(tt, time.Second)
}

// Each kind of card has its own menu, headed by its name.
func TestRightClickMenusSuitWhatTheyOpenOn(t *testing.T) {
	a, _ := fixtureApp(t, "")
	list := a.lib.CreatePlaylist("Road trip")
	a.lib.AddToPlaylist(list, a.lists.all[:3]...)
	a.changed()
	tt := ui.NewTester(a.view, 1280, 820)
	a.navigate(pageLibrary)

	a.tab = tabPlaylists
	frames(tt, time.Second)
	rightClick(t, tt, "Road trip")
	has(t, tt, "Playlist · 3 songs", "Play next", "Open", "Share…", "Add to playlist", "Rename", "Export as a file", "Delete playlist")
	picture(t, tt, "menu-playlist")
	click(t, tt, "Share…")
	frames(tt, time.Second)
	// Files on this PC have no address and cannot travel in a code.
	if a.sharing.open || a.message == "" {
		t.Fatalf("share of files only: open=%v %q", a.sharing.open, a.message)
	}

	a.tab = tabAlbums
	frames(tt, time.Second)
	rightClick(t, tt, "Soft Focus")
	has(t, tt, "Open album", "Go to artist", "Add to playlist", "Share…")
	if tt.HasText("Delete playlist") || tt.HasText("Rename") {
		t.Fatal("an album offers a playlist's choices")
	}
	picture(t, tt, "menu-album")
	click(t, tt, "Play next")
	frames(tt, time.Second)
	if len(a.queue) < 2 {
		t.Fatalf("queue %v", a.queue)
	}

	a.tab = tabArtists
	frames(tt, time.Second)
	rightClick(t, tt, "Amber Fields")
	has(t, tt, "Your songs by them", "Add to queue")
	picture(t, tt, "menu-artist")
	tt.Key(0, ui.KeyEscape)
	frames(tt, time.Second)

	a.tab = tabSongs
	frames(tt, time.Second)
	rightClick(t, tt, "After the Rain")
	has(t, tt, "Play next", "Add to playlist", "Go to album")
	picture(t, tt, "menu-song")
}

func TestAnOnlineCardHasAMenu(t *testing.T) {
	r, _, _ := onlineRig(t)
	var copied string
	r.a.imports.copy = func(text string) { copied = text }
	item := ytm.Item{Kind: ytm.Playlist, BrowseID: "VLPLonline12345", Title: "Night drive", Subtitle: "Playlist • 2026"}
	tt := ui.NewTester(func(c *ui.Context) {
		s := r.a.applyTheme(c)
		ui.Column(c).Fill().Background(s.Background).Children(func() { r.a.itemCard(c, s, "x", item) })
		r.a.toast(c, s)
	}, 700, 600)
	rightClick(t, tt, "Night drive")
	has(t, tt, "Shuffle play", "Open", "Save to your playlists", "Copy link")
	picture(t, tt, "menu-online")
	click(t, tt, "Copy link")
	frames(tt, time.Second)
	if copied != "https://music.youtube.com/playlist?list=PLonline12345" {
		t.Fatalf("copied %q", copied)
	}
	rightClick(t, tt, "Night drive")
	click(t, tt, "Save to your playlists")
	frames(tt, time.Second)
	r.settle()
	if !slices.ContainsFunc(r.a.lib.Playlists(), func(p library.Playlist) bool { return p.Source == "ytm:VLPLonline12345" }) {
		t.Fatalf("not saved (%s)", r.a.message)
	}
}
