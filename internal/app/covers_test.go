package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/artwork"
	"museflow/internal/library"
)

// Home builds far more covers than it shows. Only those on screen may be
// loaded, or they push each other out of memory and flicker.
func TestOnlyCoversOnScreenAreLoaded(t *testing.T) {
	registerFonts()
	dir := t.TempDir()
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		picture.SetRGBA(i%8, i/8, color.RGBA{200, 60, 90, 255})
	}
	var tracks []library.Track
	for i := range 150 {
		// Each song has its own folder, and so its own picture.
		folder := filepath.Join(dir, "music", itoa(i))
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(folder, "cover.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, picture); err != nil {
			t.Fatal(err)
		}
		f.Close()
		tracks = append(tracks, library.Track{Path: filepath.Join(folder, "song.mp3"), Title: "Song " + itoa(i),
			Artist: "Artist " + itoa(i), Album: "Album " + itoa(i), Seconds: 100, Added: time.Now(), Liked: true})
	}
	lib.Put(tracks...)
	for _, track := range lib.Tracks() {
		lib.Like(track.ID)
	}
	settings := lib.Settings()
	settings.Look.Still, settings.Offline = true, true
	lib.SetSettings(settings)
	art := artwork.New(filepath.Join(dir, "covers"), "", artworkBudget, nil)
	defer art.Close()
	a := newApp(lib, art, &silent{})
	a.libraryFile = filepath.Join(dir, "library.json")

	tt := ui.NewTester(a.view, 1280, 820)
	settle := func() {
		for range 100 {
			tt.Frame()
			if !art.Waiting() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	settle()
	tt.Image()
	settle()
	loaded := art.Loads()
	if loaded == 0 || loaded > 40 {
		t.Fatalf("%d pictures loaded for one screen", loaded)
	}
	// Drawing again loads nothing more.
	for range 3 {
		settle()
		tt.Image()
	}
	if got := art.Loads(); got != loaded {
		t.Fatalf("loaded again: %d, then %d", loaded, got)
	}
}

func TestBigCoversAskForASharpPicture(t *testing.T) {
	for _, c := range []struct{ from, big string }{
		{"https://i.ytimg.com/vi/dQw4w9WgXcQ/mqdefault.jpg", "https://i.ytimg.com/vi/dQw4w9WgXcQ/maxresdefault.jpg"},
		{"https://i.ytimg.com/vi/dQw4w9WgXcQ/sddefault.jpg?sqp=abc", "https://i.ytimg.com/vi/dQw4w9WgXcQ/maxresdefault.jpg"},
		{"https://yt3.googleusercontent.com/abc=w544-h544-l90-rj", "https://yt3.googleusercontent.com/abc=w1200-h1200-l90-rj"},
		{`C:\Music\song.mp3`, `C:\Music\song.mp3`},
	} {
		if got := sharper(c.from, 640); got != c.big {
			t.Errorf("%s: %s", c.from, got)
		}
		if got := sharper(c.from, 320); got != c.from {
			t.Errorf("a small cover asked for more: %s", got)
		}
	}
}
