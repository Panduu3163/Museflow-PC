package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/lyrics"
	audio "museflow/internal/player"
	"museflow/internal/remote"
	"museflow/internal/signin"
	"museflow/internal/ytm"
)

// catalogue is a made-up YouTube Music.
type catalogue struct {
	// hold keeps a download waiting until it is closed.
	hold     chan struct{}
	mu       sync.Mutex
	streams  []string
	broken   bool
	cookie   string
	rated    []string
	disliked []string
	madeByAI map[string]bool
}

// pocket is a vault in memory.
type pocket struct{ value string }

func (p *pocket) Save(v string) error { p.value = v; return nil }
func (p *pocket) Load() (string, error) {
	if p.value == "" {
		return "", signin.ErrNone
	}
	return p.value, nil
}
func (p *pocket) Delete() error { p.value = ""; return nil }

func song(id, title, artist string) ytm.Item {
	return ytm.Item{Kind: ytm.Song, VideoID: id, Title: title, Artist: artist, Album: "Night Signals", Seconds: 200,
		ArtistID: "UCartist", AlbumID: "MPREalbum"}
}

var (
	radioSongs = []ytm.Item{song("r1", "Radio One", "Halo Park"), song("r2", "Radio Two", "Halo Park"), song("r3", "Radio Three", "Halo Park")}
	album      = ytm.Item{Kind: ytm.Album, BrowseID: "MPREalbum", Title: "Night Signals", Subtitle: "Album • Halo Park"}
)

func (f *catalogue) Search(_ context.Context, query string, filter ytm.Filter) ([]ytm.Section, error) {
	if f.broken {
		return nil, ytm.ErrOffline
	}
	switch filter {
	case ytm.Albums:
		return []ytm.Section{{Title: "Albums", Items: []ytm.Item{album}}}, nil
	}
	return []ytm.Section{{Title: "Songs", Items: []ytm.Item{song("s1", "Glass Harbour", "Halo Park"), song("s2", "Low Tide", "Halo Park")}}}, nil
}

func (f *catalogue) Suggestions(_ context.Context, input string) ([]string, error) {
	return []string{input + " live"}, nil
}

func (f *catalogue) Home(_ context.Context, params string) (ytm.Page, error) {
	if params != "" {
		return ytm.Page{Sections: []ytm.Section{{Title: "Slow evenings", Items: []ytm.Item{song("c1", "Candle", "Ferns")}}}}, nil
	}
	return ytm.Page{
		Chips: []ytm.Chip{{Title: "Chill", Params: "p1"}},
		Sections: []ytm.Section{
			{Title: "Quick picks", Items: []ytm.Item{song("h1", "Paper Kites", "Ferns")}},
			{Title: "Albums for you", Items: []ytm.Item{album}},
		},
	}, nil
}

func (f *catalogue) SetSession(cookie string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cookie = cookie
	return nil
}

func (f *catalogue) Account(context.Context) (ytm.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cookie != "good" {
		return ytm.Account{}, ytm.ErrSignedOut
	}
	return ytm.Account{Name: "Test Person", Handle: "@test"}, nil
}

func (f *catalogue) Library(_ context.Context, shelf ytm.Shelf) ([]ytm.Item, error) {
	switch shelf {
	case ytm.LikedSongs:
		return []ytm.Item{song("l1", "Account Favourite", "Halo Park"), song("l2", "Second Favourite", "Halo Park")}, nil
	case ytm.FollowedArtists:
		return []ytm.Item{{Kind: ytm.Artist, BrowseID: "UCfollowed", Title: "Ferns"}}, nil
	case ytm.History:
		return []ytm.Item{song("h9", "Heard On The Phone", "Ferns")}, nil
	case ytm.SavedAlbums:
		return []ytm.Item{album}, nil
	case ytm.SavedPlaylists:
		return []ytm.Item{{Kind: ytm.Playlist, BrowseID: "VLPLmine", Title: "Morning drive"}, {Kind: ytm.Playlist, BrowseID: "VLLM", Title: "Liked Music"}}, nil
	}
	return nil, nil
}

func (f *catalogue) Dislike(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disliked = append(f.disliked, id)
	return nil
}

func (f *catalogue) MadeWithAI(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.madeByAI[id], nil
}

func (f *catalogue) Rate(_ context.Context, id string, like bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rated = append(f.rated, id+map[bool]string{true: " liked", false: " unliked"}[like])
	return nil
}

func (f *catalogue) AddToPlaylist(_ context.Context, list, video string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rated = append(f.rated, video+" added to "+list)
	return nil
}

func (f *catalogue) RemoveFromPlaylist(_ context.Context, list, video, entry string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rated = append(f.rated, video+" removed from "+list+" at "+entry)
	return nil
}

func (f *catalogue) CreatePlaylist(_ context.Context, title string, videos []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rated = append(f.rated, "created "+title+" with "+strings.Join(videos, ","))
	return "VLPLnew", nil
}

func (f *catalogue) Charts(_ context.Context, country string) (ytm.Charts, error) {
	if country == "" {
		country = "ZZ"
	}
	names := map[string]string{"ZZ": "Global", "BD": "Bangladesh"}
	return ytm.Charts{
		Country: ytm.Country{Code: country, Name: names[country]}, Countries: []ytm.Country{{Code: "ZZ", Name: "Global"}, {Code: "BD", Name: "Bangladesh"}},
		Lists:   []ytm.Item{{Kind: ytm.Playlist, BrowseID: "VLtop", Title: "Top 100 Music Videos " + names[country]}},
		Artists: []ytm.Item{{Kind: ytm.Artist, BrowseID: "UCartist", Title: "Halo Park", Rank: 1, Move: 1}},
	}, nil
}

func (f *catalogue) NewReleases(context.Context) ([]ytm.Section, error) {
	return []ytm.Section{{Title: "New releases", Items: []ytm.Item{
		{Kind: ytm.Album, BrowseID: "MPREs", Title: "Fresh Single", Subtitle: "Single • Halo Park"},
		{Kind: ytm.Album, BrowseID: "MPREa", Title: "Fresh Album", Subtitle: "Album • Halo Park"},
	}}}, nil
}

func (f *catalogue) Open(_ context.Context, id string) (ytm.Page, error) {
	return ytm.Page{Title: "Night Signals", Subtitle: "Album • 2026", Sections: []ytm.Section{{Items: []ytm.Item{
		song("a1", "Opening", "Halo Park"), song("a2", "Middle", "Halo Park"), song("a3", "Closing", "Halo Park"),
	}}}}, nil
}

func (f *catalogue) Radio(_ context.Context, id string) ([]ytm.Item, error) {
	return append([]ytm.Item{song(id, "Itself", "x")}, radioSongs...), nil
}

func (f *catalogue) Stream(_ context.Context, id string) (ytm.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken {
		return ytm.Stream{}, errors.New("YouTube will not play this song: it is private")
	}
	f.streams = append(f.streams, id)
	return ytm.Stream{URL: "https://a.googlevideo.com/" + id, Seconds: 200, Expires: time.Now().Add(time.Hour)}, nil
}

func (f *catalogue) Download(ctx context.Context, _ ytm.Stream, dir, name string, progress func(float64)) (string, error) {
	progress(0.5)
	if f.hold != nil {
		<-f.hold
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+".webm")
	return path, os.WriteFile(path, []byte("audio"), 0o600)
}

// rig runs background work for an app and hands its results back between
// frames, as the window does.
type rig struct {
	t       *testing.T
	a       *App
	tt      *ui.Tester
	mu      sync.Mutex
	pending []func()
}

func onlineRig(t *testing.T) (*rig, *silent, *catalogue) {
	a, player := fixtureApp(t, "")
	fake := &catalogue{}
	r := &rig{t: t, a: a}
	a.yt = fake
	a.words = func(context.Context, string, string, string, float64) (lyrics.Lyrics, error) {
		return lyrics.Parse("[00:01.00]a line from the internet"), nil
	}
	a.update = func(fn func()) {
		r.mu.Lock()
		r.pending = append(r.pending, fn)
		r.mu.Unlock()
	}
	r.tt = ui.NewTester(a.view, 1280, 820)
	r.settle()
	return r, player, fake
}

// settle waits for background work and applies it, until nothing more comes.
func (r *rig) settle() {
	r.t.Helper()
	for range 20 {
		r.a.work.Wait()
		r.mu.Lock()
		run := r.pending
		r.pending = nil
		r.mu.Unlock()
		for _, fn := range run {
			fn()
		}
		r.tt.Frame()
		r.tt.Advance(100 * time.Millisecond)
		r.mu.Lock()
		more := len(r.pending)
		r.mu.Unlock()
		if more == 0 {
			r.a.work.Wait()
			r.mu.Lock()
			more = len(r.pending)
			r.mu.Unlock()
			if more == 0 {
				return
			}
		}
	}
}

func (r *rig) click(label string) {
	r.t.Helper()
	click(r.t, r.tt, label)
	r.settle()
}

func (r *rig) want(texts ...string) {
	r.t.Helper()
	for _, s := range texts {
		if !r.tt.HasText(s) {
			r.t.Fatalf("the screen is missing %q", s)
		}
	}
}

func (r *rig) current() library.Track {
	t, _ := r.a.track(r.a.current)
	return t
}

func TestSearchPlaysAStreamAndRadioFollows(t *testing.T) {
	r, player, fake := onlineRig(t)
	a := r.a
	r.click("Search")
	a.focusSearch = true
	r.tt.Frame()
	r.tt.Type("glass")
	r.settle()
	r.want("Search for glass live")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	r.want("Glass Harbour", "Low Tide", "All", "Albums", "Your library")

	before := len(a.lists.all)
	r.click("Glass Harbour")
	if now := r.current(); now.Title != "Glass Harbour" || now.ID <= 0 || now.Plays != 1 {
		t.Fatalf("playing %+v", now)
	}
	if player.path != "https://a.googlevideo.com/s1" || !player.Playing() {
		t.Fatalf("player has %q", player.path)
	}
	if len(a.queue) != 4 {
		t.Fatalf("radio left %d songs queued, want the song and three like it", len(a.queue))
	}
	if len(a.lists.all) != before {
		t.Fatal("a streamed song must not be listed as on this PC")
	}
	if len(a.lists.played) == 0 || a.lists.played[0] != a.current {
		t.Fatal("a streamed song belongs in the history")
	}
	r.click("Next")
	if r.current().Title != "Radio One" || !strings.HasSuffix(player.path, "/r1") {
		t.Fatalf("next played %q from %q", r.current().Title, player.path)
	}
	if !slices.Contains(fake.streams, "r1") {
		t.Fatal("the next song's audio was not asked for")
	}
}

func TestAlbumPageLikeDownloadAndLyrics(t *testing.T) {
	r, player, _ := onlineRig(t)
	a := r.a
	r.want("Quick picks", "Albums for you", "Chill")
	r.click("Chill")
	r.want("Slow evenings")
	r.click("All")

	// Signed out, YouTube Music's own shelves are at the end of Home.
	a.scrollFor(pageHome).Y = 100000
	r.settle()
	r.click("Night Signals")
	r.want("NIGHT SIGNALS", "Opening", "Closing")
	r.click("Play")
	// The album in its order; radio and then the album again fill the rest.
	if got := titles(a, 3); !slices.Equal(got, []string{"Opening", "Middle", "Closing"}) || len(a.queue) != queueCap {
		t.Fatalf("queued %d, starting %v", len(a.queue), got)
	}
	r.click("Like Middle")
	if len(a.lists.liked) != 5 {
		t.Fatalf("%d liked, want 5", len(a.lists.liked))
	}
	r.click("More for Opening")
	if err := r.tt.ChooseMenuItem("Download"); err != nil {
		t.Fatal(err)
	}
	r.settle()
	now := r.current()
	if now.File == "" || !slices.Contains(a.lists.downloads, now.ID) || !slices.Contains(a.lists.all, now.ID) {
		t.Fatalf("download left %+v", now)
	}
	if source, ok := a.source(now); !ok || source != now.File {
		t.Fatalf("a downloaded song must play from its file, not %q", source)
	}

	r.click("Open the player")
	r.want("a line from the internet", "· Downloaded")
	r.click("Close the player")

	r.click("Back")
	r.settle()
	if a.page != pageHome {
		t.Fatal("back did not return to the home")
	}
	_ = player
}

func TestOnlineFailuresAreShownAndOfflineStaysQuiet(t *testing.T) {
	r, player, fake := onlineRig(t)
	a := r.a
	fake.broken = true
	a.submit("anything")
	a.page = pageSearch
	r.settle()
	r.want(ytm.ErrOffline.Error(), "Try again")

	a.playSong(song("zz", "Locked", "Nobody"))
	r.settle()
	if player.Loaded() || a.loading != 0 || !strings.Contains(a.message, "private") {
		t.Fatalf("message %q, loading %d", a.message, a.loading)
	}

	s := a.lib.Settings()
	s.Offline = true
	a.lib.SetSettings(s)
	a.navigate(pageHome)
	r.settle()
	if r.tt.HasText("Quick picks") || !r.tt.HasText("Speed dial") {
		t.Fatal("with online music off the home must show only this PC")
	}
}

func TestAStreamedSongResumesAfterARestart(t *testing.T) {
	r, player, _ := onlineRig(t)
	r.a.playSong(song("s9", "Carried Over", "Halo Park"))
	r.settle()
	player.at = 75 * time.Second
	r.a.shutdown()

	lib, err := library.Open(r.a.libraryFile)
	if err != nil {
		t.Fatal(err)
	}
	again := &silent{}
	b := newApp(lib, nil, again)
	t.Cleanup(b.work.Wait)
	b.yt = &catalogue{}
	b.spawn = func(fn func()) { fn() }
	restored, _ := b.track(b.current)
	if restored.Title != "Carried Over" || again.Loaded() || b.position() != 75 {
		t.Fatalf("restored %q at %v", restored.Title, b.position())
	}
	b.toggle()
	if again.path != "https://a.googlevideo.com/s9" || again.at != 75*time.Second {
		t.Fatalf("carried on from %q at %v", again.path, again.at)
	}
}

func TestAllPutsOfficialSongsFirst(t *testing.T) {
	video := ytm.Item{Kind: ytm.Song, VideoID: "v1", Title: "Fan video"}
	official := song("s1", "The Song", "x")
	band := ytm.Item{Kind: ytm.Artist, BrowseID: "UCx", Title: "The Band"}
	got := arrange([]ytm.Section{{Title: "Top result", Items: []ytm.Item{video, band}}, {Items: []ytm.Item{album, official}}},
		[]ytm.Section{{Items: []ytm.Item{official}}})
	var titles []string
	for _, s := range got {
		titles = append(titles, s.Title+":"+s.Items[0].Title)
	}
	want := []string{"Songs:The Song", "Artists:The Band", "Albums:Night Signals", "Videos and more:Fan video"}
	if !slices.Equal(titles, want) {
		t.Fatalf("got %v", titles)
	}
}

func TestChartsAndFreshDrops(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	r.click("Search")
	r.click("Muse Charts")
	r.want("MUSE CHARTS", "Global", "Top 100", "Artists", "Play chart", "Middle")
	r.click("Play chart")
	if got := titles(a, 3); !slices.Equal(got, []string{"Opening", "Middle", "Closing"}) {
		t.Fatalf("chart queued %v", got)
	}
	a.chooseCountry("BD")
	r.settle()
	r.want("Bangladesh")
	if a.lib.Settings().ChartCountry != "BD" {
		t.Fatal("the country was not remembered")
	}
	r.click("Artists")
	r.want("Halo Park")
	r.click("Back")
	if a.page != pageSearch {
		t.Fatal("back did not return to search")
	}
	r.click("Fresh Drops")
	r.want("FRESH DROPS", "Fresh Single", "Fresh Album")
	r.click("Singles")
	if r.tt.HasText("Fresh Album") || !r.tt.HasText("Fresh Single") {
		t.Fatal("the singles filter did not filter")
	}
}

func TestStatsHistoryAndRestore(t *testing.T) {
	r, player, _ := onlineRig(t)
	a := r.a
	a.playSong(song("s1", "Glass Harbour", "Halo Park"))
	r.settle()
	// A minute and a half of listening, a tick at a time.
	a.ticked = time.Now()
	for range 90 {
		a.ticked = a.ticked.Add(-time.Second)
		a.tick()
	}
	history := a.lib.History()
	if last := history[len(history)-1]; last.Seconds < 85 || last.Seconds > 95 {
		t.Fatalf("counted %.0f seconds", last.Seconds)
	}
	a.openStats(false)
	r.settle()
	r.want("minutes listened", "Top songs", "Top artists")
	week := a.summarise(history, since(0, time.Now()))
	if week.plays == 0 || len(week.songs) == 0 {
		t.Fatalf("got %+v", week)
	}
	r.click("History")
	r.want("Today", "Glass Harbour")

	backup := filepath.Join(t.TempDir(), "backup.json")
	if err := a.lib.Export(backup); err != nil {
		t.Fatal(err)
	}
	r.click("Clear history")
	r.click("Clear")
	if len(a.lib.History()) != 0 || len(a.lists.top) != 0 {
		t.Fatal("history was not cleared")
	}
	a.restoreBackup(backup)
	r.settle()
	if len(a.lib.History()) != len(history) || player.Loaded() {
		t.Fatalf("restored %d plays", len(a.lib.History()))
	}
}

func TestSignInLibraryLikesAndSignOut(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	kept := &pocket{}
	cookie, problem := "bad", error(nil)
	a.account.vault = kept
	a.account.window = func(context.Context) (string, error) { return cookie, problem }

	r.click("Settings")
	r.click("Sign in to YouTube Music")
	if a.account.signed || kept.value != "" || !r.tt.HasText("The YouTube Music session has ended; sign in again") {
		t.Fatal("a session YouTube refuses must not be kept")
	}
	problem = signin.ErrNotSignedIn
	r.click("Sign in to YouTube Music")
	r.want("The window was closed before you signed in")

	cookie, problem = "good", nil
	r.click("Sign in to YouTube Music")
	r.want("Test Person", "@test", "Sign out")
	if kept.value != "good" {
		t.Fatal("the session was not kept")
	}

	// Signing in brings the account's library over.
	if len(a.lists.followed) != 1 || len(a.lists.savedAlbums) != 1 || len(a.lists.playlists) != 1 || a.lists.playlists[0].name != "Morning drive" || len(a.lists.playlists[0].ids) != 3 {
		t.Fatalf("followed %v, albums %v, playlists %+v (%s)", a.lists.followed, a.lists.savedAlbums, a.lists.playlists, a.imports.problem)
	}
	// What was heard elsewhere shows as recent, but was not listened to here.
	heard, _ := a.track(a.videoIDs["h9"])
	if heard.Plays != 0 || heard.LastPlayed.IsZero() || a.lib.Settings().SyncedYTM.IsZero() {
		t.Fatal("the account's history did not arrive")
	}
	r.click("Library")
	r.click("Following")
	r.want("Artists you follow", "Ferns", "Saved albums", "Night Signals")
	r.click("YouTube Music")
	r.want("Account Favourite", "Second Favourite", "Play all")
	r.click("Play all")
	if len(a.queue) < 2 || r.current().Title != "Account Favourite" {
		t.Fatalf("queued %d, playing %q", len(a.queue), r.current().Title)
	}
	r.click("Unlike Second Favourite")
	if !slices.Contains(fake.rated, "l2 unliked") {
		t.Fatalf("the account was told %v", fake.rated)
	}
	r.click("Saved albums")
	r.want("Night Signals")
	r.click("Followed artists")
	r.want("Ferns")

	r.click("Settings")
	r.click("Sign out")
	r.click("Sign out")
	if a.account.signed || kept.value != "" || fake.cookie != "" {
		t.Fatalf("signing out left %q and %q", kept.value, fake.cookie)
	}
	r.click("Library")
	if r.tt.HasText("YouTube Music") {
		t.Fatal("the account's tab must go with it")
	}
}

func TestAKeptSessionIsResumedOrDropped(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	a.account.window = func(context.Context) (string, error) { return "", signin.ErrNotSignedIn }
	a.account.vault = &pocket{value: "good"}
	a.resumeSession()
	r.settle()
	if !a.account.signed || a.account.who.Name != "Test Person" {
		t.Fatalf("got %+v", a.account.who)
	}
	stale := &pocket{value: "old"}
	a.account.vault = stale
	a.resumeSession()
	r.settle()
	if a.account.signed || !a.account.lapsed || fake.cookie != "" {
		t.Fatal("a refused session must stop being used")
	}
	if stale.value != "old" {
		t.Fatal("a refused session must not be deleted without the user asking")
	}
	// It can be tried again, and given up deliberately.
	r.click("Settings")
	r.click("Try the saved sign-in again")
	r.want("Forget it")
	r.click("Forget it")
	r.click("Sign out")
	if stale.value != "" || a.account.lapsed {
		t.Fatal("forgetting must delete it")
	}
}

func TestSongsGoToAccountPlaylists(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	a.account.vault = &pocket{}
	a.account.window = func(context.Context) (string, error) { return "good", nil }
	a.signIn()
	r.settle()
	r.click("Library")
	r.click("YouTube Music")
	r.click("More for Account Favourite")
	r.click("Saved playlists") // closes the menu; the list is now fetched
	r.click("Liked songs")
	r.click("More for Account Favourite")
	if err := r.tt.ChooseMenuItem("Add to YouTube Music playlist", "Morning drive"); err != nil {
		t.Fatal(err)
	}
	r.settle()
	if !slices.Contains(fake.rated, "l1 added to VLPLmine") {
		t.Fatalf("the account was told %v", fake.rated)
	}
	r.click("More for Account Favourite")
	if err := r.tt.ChooseMenuItem("Add to YouTube Music playlist", "Liked Music"); err == nil {
		t.Fatal("the liked list cannot be added to")
	}
	r.tt.CloseMenu()
	r.click("More for Account Favourite")
	if err := r.tt.ChooseMenuItem("Add to YouTube Music playlist", "New playlist…"); err != nil {
		t.Fatal(err)
	}
	r.settle()
	r.tt.Type("Night")
	r.settle()
	r.click("Create")
	if !slices.Contains(fake.rated, "created Night with l1") {
		t.Fatalf("the account was told %v", fake.rated)
	}
}

func TestARefusedStreamIsAskedForOnceMore(t *testing.T) {
	r, player, fake := onlineRig(t)
	a := r.a
	a.playSong(song("s7", "Stubborn", "Halo Park"))
	r.settle()
	player.done, player.fault = true, errors.New("Server returned 403 Forbidden")
	a.tick()
	player.done, player.fault = false, nil
	r.settle()
	asked := 0
	for _, id := range fake.streams {
		if id == "s7" {
			asked++
		}
	}
	if asked != 2 || !player.Playing() || r.current().Title != "Stubborn" {
		t.Fatalf("asked %d times, playing %v", asked, player.Playing())
	}
	// Refused again, the whole song is fetched and played from this PC.
	player.done, player.fault = true, errors.New("Server returned 403 Forbidden")
	a.tick()
	player.done, player.fault = false, nil
	r.settle()
	file, ok := a.copyOf("s7")
	if !ok || player.path != file || !player.Playing() {
		t.Fatalf("playing %q, copy %q %v", player.path, file, ok)
	}
	player.done, player.fault = true, errors.New("Server returned 403 Forbidden")
	a.tick()
	if player.Loaded() || !strings.Contains(a.message, "403") || strings.Contains(a.message, "Server returned") {
		t.Fatalf("a third failure must be reported plainly: %q", a.message)
	}
	// Choosing the song again starts afresh.
	player.done, player.fault = false, nil
	a.playSong(song("s7", "Stubborn", "Halo Park"))
	r.settle()
	player.done, player.fault = true, errors.New("Server returned 403 Forbidden")
	a.tick()
	player.done, player.fault = false, nil
	r.settle()
	if !player.Playing() {
		t.Fatalf("a song refused once before must still be rescued: %q", a.message)
	}
}

func TestAStreamCutShortCarriesOnFromWhereItWas(t *testing.T) {
	r, player, fake := onlineRig(t)
	a := r.a
	a.playSong(song("s8", "Interrupted", "Halo Park"))
	r.settle()
	plays := len(a.lib.History())
	player.at = 90 * time.Second
	player.done, player.fault = true, fmt.Errorf("%w: 403 Forbidden", audio.ErrCut)
	a.tick()
	player.done, player.fault = false, nil
	r.settle()
	if len(fake.streams) != 2 || !player.Playing() || player.at != 90*time.Second || len(a.lib.History()) != plays {
		t.Fatalf("asked %v, at %v, plays %d of %d", fake.streams, player.at, len(a.lib.History()), plays)
	}
	// The same grumble at the very end is an ordinary end.
	player.at = 196 * time.Second
	player.done, player.fault = true, fmt.Errorf("%w: end of file", audio.ErrCut)
	a.tick()
	player.done, player.fault = false, nil
	r.settle()
	if strings.Contains(a.message, "Could not play") || slices.Contains(fake.streams[2:], "s8") {
		t.Fatalf("the end was taken for trouble: %q %v", a.message, fake.streams)
	}
}

func TestAPhoneBackupIsRestoredWithoutItsSettings(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	file := filepath.Join(t.TempDir(), "museflow-backup.json")
	// One song is also a file on this PC; one was only ever on the phone.
	backup := `{"schemaVersion":4,"settingsIncluded":true,"settings":{"theme":"LIGHT"},"historyIncluded":true,
	"likedSongs":[{"key":"yt:dQw4w9WgXcQ","title":"From The Phone","artist":"Ferns","duration":"3:00","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC"},
	 {"key":"local:content://9","title":"Velvet Hours","artist":"The Quiet Lines","sourceId":"content://9","sourceType":"LOCAL_DEVICE"},
	 {"key":"local:content://8","title":"Only On The Phone","artist":"Nobody","sourceId":"content://8","sourceType":"LOCAL_DEVICE"}],
	"playlists":[{"name":"Phone mix","createdAt":1,"tracks":[{"key":"yt:dQw4w9WgXcQ","title":"From The Phone","artist":"Ferns","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","addedAt":1}]}],
	"followedArtists":[{"artistId":"UCferns","name":"Ferns","sourceType":"YOUTUBE_MUSIC","followedAt":1}],"savedAlbums":[],
	"playbackHistory":[{"key":"yt:dQw4w9WgXcQ","title":"From The Phone","artist":"Ferns","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","playedAt":1700000000000,"playCount":1}],
	"playbackEvents":[],"listeningSessions":[]}`
	if err := os.WriteFile(file, []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}
	plays := len(a.lib.History())
	for range 2 { // restoring twice must add nothing twice
		a.openFile(file)
		r.settle()
	}
	if a.lib.Settings().Light {
		t.Fatal("the phone's settings must not be applied")
	}
	if got := len(a.lib.History()); got != plays+1 {
		t.Fatalf("history grew by %d", got-plays)
	}
	liked := map[string]bool{}
	for _, id := range a.lists.liked {
		track, _ := a.track(id)
		liked[track.Title] = true
	}
	if !liked["From The Phone"] || !liked["Velvet Hours"] || liked["Only On The Phone"] {
		t.Fatalf("liked %v", liked)
	}
	if len(a.lists.playlists) != 1 || len(a.lists.followed) != 1 || !strings.Contains(a.imports.note, "1 song was only files") {
		t.Fatalf("playlists %d, followed %d, note %q", len(a.lists.playlists), len(a.lists.followed), a.imports.note)
	}
}

func TestImportingALinkAndFollowing(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	r.click("Library")
	r.click("Import")
	r.want("BRING YOUR MUSIC", "A link", "A file")
	a.imports.link = "https://music.youtube.com/playlist?list=PLshared"
	r.click("Import")
	if len(a.lists.playlists) != 1 || a.lists.playlists[0].name != "Night Signals" || len(a.lists.playlists[0].ids) != 3 {
		t.Fatalf("got %+v (%s)", a.lists.playlists, a.imports.problem)
	}
	a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: "UCartist", Title: "Halo Park"})
	r.settle()
	r.click("Follow")
	if len(a.lists.followed) != 1 {
		t.Fatal("not followed")
	}
	r.click("Following")
	if len(a.lists.followed) != 0 {
		t.Fatal("not unfollowed")
	}
}

func TestThePhoneRemoteControlsTheApp(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.joinPhone(filepath.Join(t.TempDir(), "remote.key"))
	defer a.phone.server.Close()
	// The panel, with nothing switched on: nothing listens.
	a.openPhone()
	r.settle()
	r.want("Control from your phone", "Remote in the phone's browser", "MuseFlow on your Android phone")
	a.phone.open = false
	if len(a.phone.server.Addresses()) != 0 {
		t.Fatal("listening before being asked")
	}

	// The phone's calls arrive on other goroutines and are run on this one.
	phone := desk{a}
	do := func(fn func()) {
		done := make(chan struct{})
		go func() { fn(); close(done) }()
		for {
			select {
			case <-done:
				return
			default:
				r.settle()
				time.Sleep(time.Millisecond)
			}
		}
	}
	var state remote.State
	var found []remote.Song
	a.playList(a.lists.all, 0)
	r.settle()
	do(func() {
		state, _ = phone.State()
		if err := phone.Do("pause", 0); err != nil {
			t.Error(err)
		}
	})
	if !state.Playing || state.Title == "" || len(state.Queue) != 40 || a.player.Playing() {
		t.Fatalf("%+v playing=%v", state, a.player.Playing())
	}
	do(func() {
		phone.Do("pause", 0) // twice is still paused
		phone.Do("volume", 0.25)
		if err := phone.Play(state.Queue[1].ID); err != nil {
			t.Error(err)
		}
		state, _ = phone.State()
	})
	if a.volume != 0.25 || a.index != 2 || !state.Playing {
		t.Fatalf("volume %v, index %d, %+v", a.volume, a.index, state)
	}
	do(func() {
		found, _ = phone.Search(context.Background(), "velvet")
		if len(found) == 0 {
			return
		}
		if err := phone.Play(found[len(found)-1].ID); err != nil {
			t.Error(err)
		}
		state, _ = phone.State()
	})
	if len(found) == 0 || state.Title != found[len(found)-1].Title {
		t.Fatalf("found %v, now %q", found, state.Title)
	}
	do(func() {
		if phone.Do("format the disk", 0) == nil || phone.Play("q999") == nil {
			t.Error("want errors")
		}
	})
}

// A suggestion is inside the list that submitting replaces.
func TestChoosingASuggestionSearches(t *testing.T) {
	r, _, _ := onlineRig(t)
	r.click("Search")
	r.a.focusSearch = true
	r.tt.Frame()
	r.tt.Type("glass")
	r.settle()
	r.click("Search for glass live")
	r.want("Glass Harbour")
	r.click("Albums")
	r.want("Night Signals")
	r.click("All")
	r.want("Glass Harbour")
}

// One button downloads, cancels and removes.
func TestTheDownloadButtonDoesAllOfIt(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	a.playSong(song("d1", "Keep Me", "Halo Park"))
	r.settle()
	a.openPlayer()
	frames(r.tt, time.Second) // the player slides up
	r.click("Download")
	current := r.current()
	if current.File == "" {
		t.Fatalf("not downloaded: %q", a.message)
	}
	r.click("Remove download")
	r.click("Remove")
	if r.current().File != "" {
		t.Fatal("not removed")
	}
	if _, err := os.Stat(current.File); !os.IsNotExist(err) {
		t.Fatalf("the file is still there: %v", err)
	}
	// Cancelling one under way leaves nothing behind and says nothing wrong.
	held := make(chan struct{})
	fake.hold = held
	a.download(a.current)
	a.cancelDownload("d1")
	close(held)
	r.settle()
	if _, busy := a.downloading["d1"]; busy || r.current().File != "" || strings.Contains(a.message, "Could not") {
		t.Fatalf("after cancelling: %q", a.message)
	}
}

// The wheel over a sideways shelf must glide the page, not jump it.
func TestTheWheelOverAShelfGlides(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.setLook(func(l *library.Look) { l.Still = false })
	tt := ui.NewTester(a.view, 1280, 820)
	frames(tt, time.Second)
	at, ok := tt.Find("Speed dial")
	if !ok {
		t.Fatal("no shelf")
	}
	_ = at
	card, ok := tt.Find("Previous cover")
	if !ok {
		t.Fatal("no covers")
	}
	tt.Wheel(card.X+200, card.Y, 0, 300)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	early := a.scrollFor(pageHome).Y
	frames(tt, time.Second)
	if late := a.scrollFor(pageHome).Y; late < 250 || early >= late {
		t.Fatalf("after 40ms %v, after a second %v", early, late)
	}
}
