package imports

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"museflow/internal/ytm"
)

// Reads one of Spotify's own public playlists and finds its first songs on
// YouTube Music. Set MUSEFLOW_ONLINE_TEST=1 to run it.
func TestLiveSpotifyLinkAndMatching(t *testing.T) {
	if os.Getenv("MUSEFLOW_ONLINE_TEST") == "" {
		t.Skip("set MUSEFLOW_ONLINE_TEST=1 to ask Spotify and YouTube Music")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 20 * time.Second}
	list, err := PublicSpotify(ctx, client, SpotifyEmbed, SpotifyPlaylist, "37i9dQZF1DXcBWIGoYBM5M")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%q: %d songs; note %q", list.Name, len(list.Tracks), list.Note)
	tracks := list.Tracks[:min(12, len(list.Tracks))]
	found, err := Match(ctx, Songs(ytm.New().Search), tracks, nil)
	if err != nil {
		t.Fatal(err)
	}
	matched := 0
	for i, item := range found {
		if item.VideoID != "" {
			matched++
		} else {
			t.Logf("not found: %q by %v (%.0fs)", tracks[i].Title, tracks[i].Artists, tracks[i].Seconds)
		}
	}
	t.Logf("matched %d of %d", matched, len(tracks))
	if matched < len(tracks)*2/3 {
		t.Error("too few songs matched")
	}
}
