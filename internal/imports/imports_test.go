package imports

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"museflow/internal/ytm"
)

func TestLinksAreRecognised(t *testing.T) {
	for input, want := range map[string]struct {
		kind Kind
		id   string
	}{
		"https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M?si=x": {SpotifyPlaylist, "37i9dQZF1DXcBWIGoYBM5M"},
		"https://open.spotify.com/intl-de/album/4aawyAB9vmqN3uQ7FjRGTy": {SpotifyAlbum, "4aawyAB9vmqN3uQ7FjRGTy"},
		"spotify:track:11dFghVXANMlKmJXsNCbNl":                          {SpotifyTrack, "11dFghVXANMlKmJXsNCbNl"},
		"https://music.youtube.com/playlist?list=PLabc_123":             {YouTubePlaylist, "PLabc_123"},
		"music.youtube.com/browse/VLPLxyz":                              {YouTubePlaylist, "PLxyz"},
		"https://music.youtube.com/browse/MPREb_abc":                    {YouTubeAlbum, "MPREb_abc"},
		"https://youtu.be/dQw4w9WgXcQ":                                  {YouTubeSong, "dQw4w9WgXcQ"},
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":                   {YouTubeSong, "dQw4w9WgXcQ"},
		"https://example.com/playlist?list=PL1":                         {Unknown, ""},
		"not a link":                                                    {Unknown, ""},
	} {
		if kind, id := ParseLink(input); kind != want.kind || id != want.id {
			t.Errorf("%s gave %d %q", input, kind, id)
		}
	}
}

func TestPublicSpotifyPage(t *testing.T) {
	page := `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"state":{"data":{"entity":{"name":"Road","subtitle":"Spotify","trackList":[` +
		`{"title":"Harbour","subtitle":"The Band, Other","duration":201000},{"title":" "}]}}}}}}</script></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/playlist/abc" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, page)
	}))
	defer server.Close()
	got, err := PublicSpotify(context.Background(), server.Client(), server.URL+"/", SpotifyPlaylist, "abc")
	if err != nil || got.Name != "Road" || len(got.Tracks) != 1 || got.Tracks[0].Artists[1] != "Other" || got.Tracks[0].Seconds != 201 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := PublicSpotify(context.Background(), server.Client(), server.URL+"/", SpotifyAlbum, "abc"); err == nil {
		t.Fatal("a missing page must be an error")
	}
}

func song(title, artist string, seconds float64) ytm.Item {
	return ytm.Item{Kind: ytm.Song, VideoID: "v-" + title, Title: title, Artist: artist, Seconds: seconds}
}

func TestOnlyTheSameSongIsAccepted(t *testing.T) {
	want := Track{Title: "Harbour - Remastered 2011", Artists: []string{"The Band"}, Seconds: 200}
	for name, c := range map[string]struct {
		found ytm.Item
		same  bool
	}{
		"same":          {song("Harbour (feat. Someone)", "The Band, Someone", 204), true},
		"another song":  {song("Harbour Lights", "The Band", 200), false},
		"a cover":       {song("Harbour", "Cover Crew", 200), false},
		"another cut":   {song("Harbour", "The Band", 320), false},
		"not a song":    {ytm.Item{Kind: ytm.Album, Title: "Harbour", Artist: "The Band"}, false},
		"length unsaid": {song("Harbour", "The Band", 0), true},
	} {
		if Same(c.found, want) != c.same {
			t.Errorf("%s: %v", name, !c.same)
		}
	}
}

func TestMatchKeepsOrderAndGivesUpWhenOffline(t *testing.T) {
	search := func(_ context.Context, query string) ([]ytm.Item, error) {
		title, _, _ := strings.Cut(query, " ")
		if title == "Missing" {
			return []ytm.Item{song("Something", "x", 0)}, nil
		}
		return []ytm.Item{song(title, "Artist", 0)}, nil
	}
	tracks := []Track{{Title: "One", Artists: []string{"Artist"}}, {Title: "Missing", Artists: []string{"Artist"}}, {Title: "Known", VideoID: "abc"}}
	done := 0
	got, err := Match(context.Background(), search, tracks, func(n int) { done = n })
	if err != nil || done != 3 || got[0].VideoID != "v-One" || got[1].VideoID != "" || got[2].VideoID != "abc" {
		t.Fatalf("got %+v, %v after %d", got, err, done)
	}
	offline := func(context.Context, string) ([]ytm.Item, error) { return nil, ytm.ErrOffline }
	if _, err := Match(context.Background(), offline, make([]Track, 200), nil); !errors.Is(err, ytm.ErrOffline) {
		t.Fatalf("got %v", err)
	}
}

func TestSpotifyDataDownload(t *testing.T) {
	file := filepath.Join(t.TempDir(), "my_spotify_data.zip")
	f, _ := os.Create(file)
	z := zip.NewWriter(f)
	for name, content := range map[string]string{
		"Spotify Account Data/Playlist1.json":   `{"playlists":[{"name":"Morning","items":[{"track":{"trackName":"Harbour","artistName":"The Band","albumName":"Sea"}},{"track":null}]},{"name":"Empty","items":[]}]}`,
		"Spotify Account Data/YourLibrary.json": `{"tracks":[{"artist":"The Band","album":"Sea","track":"Tide"}]}`,
		"Spotify Account Data/Userdata.json":    `{"email":"nobody@example.com"}`,
	} {
		w, _ := z.Create(name)
		io.WriteString(w, content)
	}
	z.Close()
	f.Close()
	lists, err := Export(file)
	if err != nil || len(lists) != 2 {
		t.Fatalf("got %+v, %v", lists, err)
	}
	for _, list := range lists {
		if len(list.Tracks) != 1 || list.Liked != (list.Name == "Liked songs") {
			t.Fatalf("got %+v", list)
		}
	}
	if _, err := Export(filepath.Join(t.TempDir(), "nothing.zip")); err == nil {
		t.Fatal("a missing file must be an error")
	}
}
