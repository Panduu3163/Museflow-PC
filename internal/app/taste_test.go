package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

func TestTasteIsReadFromWhatWasLikedAndPlayed(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	tracks := []library.Track{
		{ID: 1, Title: "a", Artist: "Akon, Vishal", ArtistID: "UCakon", Liked: true, Plays: 3, LastPlayed: now.Add(-time.Hour)},
		{ID: 2, Title: "b", Artist: "Akon", Plays: 2, LastPlayed: now.AddDate(0, -2, 0)},
		{ID: 3, Title: "c", Artist: "Ben", Liked: true},
		{ID: 4, Title: "d", Artist: "Cy"},
	}
	history := []library.Play{{Track: 1, At: now.Add(-time.Hour), Seconds: 180}, {Track: 1, At: now.Add(-2 * time.Hour), Seconds: 120},
		{Track: 2, At: now.AddDate(0, -2, 0)}}
	got := tasteOf(tracks, history, now)
	if len(got.artists) != 2 || got.artists[0].name != "Akon" || got.artists[0].id != "UCakon" || got.artists[0].plays != 5 {
		t.Fatalf("artists %+v", got.artists)
	}
	if !slices.Equal(got.onRepeat, []int{1}) {
		t.Fatalf("on repeat %v", got.onRepeat)
	}
	// Liked or played twice and left alone for a while.
	slices.Sort(got.rediscover)
	if !slices.Equal(got.rediscover, []int{2, 3}) {
		t.Fatalf("rediscover %v", got.rediscover)
	}
	if got.weekPlays != 2 || got.weekSongs != 1 || got.weekMinutes != 5 || got.weekArtist != "Akon" {
		t.Fatalf("week %+v", got)
	}
}

func TestASongWithoutAPictureGetsItsVideoStill(t *testing.T) {
	path, _ := artOf(library.Track{Video: "dQw4w9WgXcQ"})
	if path != "https://i.ytimg.com/vi/dQw4w9WgXcQ/mqdefault.jpg" {
		t.Fatal(path)
	}
	// A card for an album or artist has no video to take a still from.
	if path, _ := artOf(library.Track{Video: "MPREb_abcdefgh123"}); path != "" {
		t.Fatal(path)
	}
}

// Home follows what a restore brings: the week, the favourites, the artists
// and the online rows made from them.
func TestHomeChangesWhenAPhoneBackupArrives(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	before := len(a.tasteNow().favourites)
	ms := time.Now().Add(-time.Hour).UnixMilli()
	track := `"key":"yt:dQw4w9WgXcQ","title":"Phone Favourite","artist":"Halo Park","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","artistId":"UCartist"`
	backup := `{"schemaVersion":4,"likedSongs":[{` + track + `}],"playlists":[],"followedArtists":[],"savedAlbums":[],
	"playbackHistory":[{` + track + `,"playedAt":` + itoa(int(ms)) + `,"playCount":9}],
	"playbackEvents":[{"trackKey":"yt:dQw4w9WgXcQ","playedAt":` + itoa(int(ms)) + `,"listenedMs":60000},{"trackKey":"yt:dQw4w9WgXcQ","playedAt":` + itoa(int(ms+5000)) + `,"listenedMs":60000}],
	"listeningSessions":[]}`
	file := filepath.Join(t.TempDir(), "museflow-backup.json")
	if err := os.WriteFile(file, []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFile(file)
	r.settle()
	a.navigate(pageHome)
	r.tt = ui.NewTester(a.view, 1280, 6000)
	r.settle()
	found := a.tasteNow()
	if len(found.favourites) != before+1 || !slices.ContainsFunc(found.artists, func(f favouriteArtist) bool { return f.name == "Halo Park" && f.id == "UCartist" }) {
		t.Fatalf("the taste did not change: %+v", found.artists)
	}
	if !slices.ContainsFunc(r.tt.Texts(), func(s string) bool { return strings.HasPrefix(s, "This week:") }) {
		t.Fatalf("no week on screen: %v", r.tt.Texts())
	}
	r.want("Your top artists", "On repeat", "Picked for you", "Halo Park", "Muse Charts", "Fresh Drops")
}
