package ytm

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Asks the real service, with well-known music. Set MUSEFLOW_ONLINE_TEST=1 to
// run it; it shows what the pages hold, so that a change of shape is seen.
func TestLiveCatalogueAndAudio(t *testing.T) {
	if os.Getenv("MUSEFLOW_ONLINE_TEST") == "" {
		t.Skip("set MUSEFLOW_ONLINE_TEST=1 to ask YouTube Music")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := New()
	// The sign-out check rests on the service saying whether it knows us.
	answer, err := c.post(ctx, webMusic, "account/account_menu", nil, nil)
	if err != nil || loggedIn(answer) != "0" {
		t.Errorf("a stranger is told logged_in=%q: %v", loggedIn(answer), err)
	}

	show := func(label string, sections []Section) {
		for _, s := range sections {
			first := s.Items[0]
			t.Logf("%s | %q: %d items; first %s %q by %q album %q %.0fs art=%v", label, s.Title, len(s.Items),
				first.Kind, first.Title, first.Artist, first.Album, first.Seconds, first.Thumbnail != "")
		}
	}
	suggestions, err := c.Suggestions(ctx, "vivaldi four")
	t.Logf("suggestions: %v %v", suggestions, err)
	if len(suggestions) == 0 {
		t.Error("no suggestions")
	}
	all, err := c.Search(ctx, "vivaldi four seasons", All)
	if err != nil || len(all) == 0 {
		t.Fatalf("search: %v (%d sections)", err, len(all))
	}
	show("all", all)

	var song, album, artist Item
	for _, filter := range []Filter{Songs, Albums, Artists, Playlists} {
		found, err := c.Search(ctx, "daft punk", filter)
		if err != nil || len(found) == 0 {
			t.Fatalf("%s: %v", FilterNames[filter], err)
		}
		show(FilterNames[filter], found)
		first := found[len(found)-1].Items[0]
		want := []Kind{"", Song, Album, Artist, Playlist}[filter]
		for _, s := range found {
			for _, item := range s.Items {
				if item.Kind != want {
					t.Errorf("%s returned a %s: %s", FilterNames[filter], item.Kind, item.Title)
				}
			}
		}
		switch filter {
		case Songs:
			song = first
			if first.Kind != Song || first.Artist == "" || first.Seconds == 0 {
				t.Errorf("song result lacks detail: %+v", first)
			}
		case Albums:
			album = first
		case Artists:
			artist = first
		}
	}
	for label, item := range map[string]Item{"album": album, "artist": artist} {
		page, err := c.Open(ctx, item.BrowseID)
		if err != nil {
			t.Fatalf("%s %q: %v", label, item.Title, err)
		}
		t.Logf("%s page: title %q subtitle %q art=%v songs=%d", label, page.Title, page.Subtitle, page.Thumbnail != "", len(page.Songs()))
		show(label, page.Sections)
		if page.Title == "" || len(page.Songs()) == 0 {
			t.Errorf("%s page lacks a title or songs", label)
		}
	}
	home, err := c.Home(ctx, "")
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	t.Logf("home: %d chips %v", len(home.Chips), home.Chips[:min(3, len(home.Chips))])
	show("home", home.Sections)
	if len(home.Sections) == 0 {
		t.Error("the home page is empty")
	}
	charts, err := c.Charts(ctx, "US")
	if err != nil || len(charts.Lists) == 0 || len(charts.Artists) < 10 || len(charts.Countries) < 20 || charts.Country.Code != "US" {
		t.Fatalf("charts: %v: %d lists, %d artists, %d countries, %+v", err, len(charts.Lists), len(charts.Artists), len(charts.Countries), charts.Country)
	}
	ranked, err := c.Open(ctx, charts.Lists[0].BrowseID)
	if err != nil || len(ranked.Songs()) < 10 || ranked.Songs()[0].Rank != 1 {
		t.Fatalf("chart songs: %v (%d)", err, len(ranked.Songs()))
	}
	t.Logf("charts: %s, %d lists (%s), #1 %q, artist #1 %q, %d countries", charts.Country.Name, len(charts.Lists),
		ChartName(charts.Lists[0].Title), ranked.Songs()[0].Title, charts.Artists[0].Title, len(charts.Countries))
	releases, err := c.NewReleases(ctx)
	if err != nil || len(releases) == 0 {
		t.Fatalf("new releases: %v", err)
	}
	show("releases", releases)

	radio, err := c.Radio(ctx, song.VideoID)
	t.Logf("radio: %d songs %v", len(radio), err)
	if len(radio) < 5 {
		t.Fatal("the radio is too short")
	}

	start := time.Now()
	stream, err := c.Stream(ctx, song.VideoID)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	t.Logf("stream in %v, %.0fs, expires in %v", time.Since(start), stream.Seconds, time.Until(stream.Expires).Round(time.Minute))
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not on the PATH")
	}
	dir := t.TempDir()
	last := 0.0
	file, err := c.Download(ctx, stream, dir, song.VideoID, func(done float64) { last = done })
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	info, _ := os.Stat(file)
	t.Logf("downloaded %s, %d bytes, progress %.2f", filepath.Ext(file), info.Size(), last)
	if left, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(left) != 0 || last < 0.999 || info.Size() < 1<<20 {
		t.Errorf("the download is incomplete: %v", left)
	}
	stopped, stop := context.WithCancel(ctx)
	if _, err := c.Download(stopped, stream, t.TempDir(), song.VideoID, func(float64) { stop() }); err == nil {
		t.Error("a stopped download must fail")
	}
	// Three seconds from the middle shows that seeking works over the net.
	out, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-user_agent", stream.UserAgent, "-ss", "60", "-t", "3",
		"-i", stream.URL, "-f", "s16le", "-ac", "2", "-ar", "48000", "pipe:1").Output()
	if err != nil || len(out) < 3*48000*4*9/10 {
		t.Fatalf("decoding the stream: %v (%d bytes)", err, len(out))
	}
}
