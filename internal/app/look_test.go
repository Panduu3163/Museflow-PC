package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

// frames lets animations run for a while.
func frames(tt *ui.Tester, d time.Duration) {
	for range int(d / (50 * time.Millisecond)) {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
}

func TestDraggingTheQueueReorders(t *testing.T) {
	a, _ := fixtureApp(t, "")
	ids := a.lists.all[:5]
	a.playList(ids, 0)
	a.setQueue(a.queueEntries()[:5]) // without what fills it up
	for _, c := range []struct {
		rows []int
		to   int
		want []int
	}{
		{[]int{0}, 4, []int{2, 3, 4, 1}},
		{[]int{3}, 0, []int{1, 2, 3, 4}},
		{[]int{1, 3}, 0, []int{2, 4, 1, 3}},
		{[]int{9}, 1, []int{2, 4, 1, 3}},
	} {
		a.reorderUpcoming(c.rows, c.to)
		var want []int
		for _, i := range c.want {
			want = append(want, ids[i])
		}
		if !slices.Equal(a.queue[1:], want) || a.queue[0] != ids[0] {
			t.Fatalf("moving %v to %d: got %v, want %v", c.rows, c.to, a.queue[1:], want)
		}
	}
}

func TestTheLookIsChosenAndKept(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 2400)
	a.playList(a.lists.all, 0)
	frames(tt, time.Second)
	click(t, tt, "Settings")
	for _, label := range []string{"Appearance", "Pure black", "Ocean", "Very round", "Monochrome",
		"Player", "Live mesh background", "Wavy seek bar", "Wheel"} {
		click(t, tt, label)
	}
	a.settingsTab = "Lyrics"
	tt.Frame()
	for _, label := range []string{"Large", "Centre the lyrics"} {
		click(t, tt, label)
	}
	want := library.Look{Black: true, Accent: "#3b6fe0", Player: "mesh", Seek: "wavy", Transport: "wheel", Corner: 44, LyricSize: 36, Mono: true, LyricCentred: true, Still: true}
	if got := a.lib.Settings().Look; got != want {
		t.Fatalf("got %+v", got)
	}
	// The player and the mini player draw with those choices.
	a.openPlayer()
	frames(tt, time.Second)
	if !tt.HasText("NOW PLAYING") {
		t.Fatal("no player")
	}
	for _, style := range backgrounds {
		a.setLook(func(l *library.Look) { l.Player, l.Bar, l.Still = style.key, style.key, false })
		frames(tt, 100*time.Millisecond)
		tt.Image()
	}
	for _, style := range seekStyles {
		a.setLook(func(l *library.Look) { l.Seek = style.key })
		frames(tt, 100*time.Millisecond)
		tt.Image()
	}
	mini := ui.NewTester(a.miniView, miniWidth, miniHeight)
	mini.Image()
}

func TestPagesMoveAsTheAppDoes(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.setLook(func(l *library.Look) { l.Still = false })
	tt := ui.NewTester(a.view, 1280, 820)
	frames(tt, time.Second)
	for _, label := range []string{"Library", "Home", "Settings", "Library", "Albums", "Soft Focus", "Home"} {
		click(t, tt, label)
		frames(tt, 700*time.Millisecond)
	}
	// Nothing of the pages left behind is still on screen.
	if tt.HasText("Sort by") || tt.HasText("Appearance") || !tt.HasText("Speed dial") {
		t.Fatalf("on screen: %v", tt.Texts())
	}
}

func TestSwipingTheCoverAndAmbientMode(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.setLook(func(l *library.Look) { l.Still = false })
	tt := ui.NewTester(a.view, 1280, 820)
	a.playList(a.lists.all, 1)
	a.openPlayer()
	frames(tt, time.Second)
	drag := func(by float32) {
		at, ok := tt.Find("Cover; drag to change songs")
		if !ok {
			t.Fatal("no cover")
		}
		x, y := at.X+at.W/2, at.Y+at.H/2
		tt.Press(x, y)
		for i := 1; i <= 5; i++ {
			tt.Move(x+by*float32(i)/5, y)
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		tt.Release(x+by, y)
		frames(tt, 500*time.Millisecond)
	}
	drag(-260)
	if a.index != 2 {
		t.Fatalf("a pull to the left: index %d", a.index)
	}
	drag(30) // too little to mean anything
	if a.index != 2 {
		t.Fatalf("a nudge changed the song: index %d", a.index)
	}
	drag(260)
	if a.index != 1 {
		t.Fatalf("a pull to the right: index %d", a.index)
	}
	click(t, tt, "Ambient mode")
	frames(tt, time.Second)
	if !a.fx.ambient || !tt.HasText(time.Now().Format("Monday, 2 January")) {
		t.Fatal("no ambient screen")
	}
	click(t, tt, "Leave ambient mode")
	frames(tt, time.Second)
	if a.fx.ambient {
		t.Fatal("still ambient")
	}
}

func TestMixesFollowWhatIsPlayedAndWhen(t *testing.T) {
	var tracks []library.Track
	for i, artist := range []string{"Ana", "Ana", "Ben", "Ben", "Cy", "Cy", "Dee"} {
		tracks = append(tracks, library.Track{ID: i + 1, Title: itoa(i), Artist: artist, Plays: 1})
	}
	night := time.Date(2026, 12, 28, 23, 0, 0, 0, time.Local)
	history := []library.Play{{Track: 5, At: night.AddDate(0, 0, -1)}, {Track: 3, At: night.Add(-13 * time.Hour)}}
	mixes := mixesOf(tracks, history, night)
	if len(mixes) != 3 || mixes[0].name != "Late Night Velvet" || mixes[0].ids[0] != 5 || mixes[1].name != "Daily Mix 1" {
		t.Fatalf("got %+v", mixes)
	}
	// In the morning another song leads, and nothing played means no mixes.
	if got := mixesOf(tracks, history, night.Add(-13*time.Hour)); got[0].name != "Midday Focus Flow" || got[0].ids[0] != 3 {
		t.Fatalf("got %+v", got[0])
	}
	if got := mixesOf([]library.Track{{ID: 1, Artist: "Ana"}}, nil, night); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// A library brought from the phone or an account has no files on this PC. Its
// songs must be where its counts say they are.
func TestAnOnlineLibraryIsListed(t *testing.T) {
	registerFonts()
	lib, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	settings := lib.Settings()
	settings.Look.Still = true
	lib.SetSettings(settings)
	a := newApp(lib, nil, &silent{})
	a.libraryFile = filepath.Join(t.TempDir(), "library.json")
	var tracks []library.Track
	for i := range 3000 {
		video := "v" + itoa(i)
		tracks = append(tracks, library.Track{Path: "ytm:" + video, Video: video, Title: "Song " + itoa(10000+i),
			Artist: "Artist " + itoa(i%90), Album: "Album " + itoa(i%200), Seconds: 200, Added: time.Now()})
	}
	a.lib.Put(tracks...)
	a.refresh()
	var liked, listed []int
	for _, track := range a.tracks {
		switch {
		case len(liked) < 1200:
			liked = append(liked, track.ID)
		case len(listed) < 300:
			listed = append(listed, track.ID)
		}
	}
	a.lib.Like(liked...)
	a.lib.ImportPlaylist("Phone mix", "phone:1", listed)
	a.refresh()
	if len(a.lists.all) != 1500 || len(a.lists.online) != 1500 || len(a.lists.onPC) != 0 || len(a.lists.albums) == 0 || len(a.lists.artists) != 90 {
		t.Fatalf("all %d, albums %d, artists %d", len(a.lists.all), len(a.lists.albums), len(a.lists.artists))
	}

	// One soundtrack, two singers: one album.
	a.lib.Put(library.Track{Path: "ytm:s1", Video: "s1", Title: "A", Artist: "One", Album: "Film", AlbumID: "MPREfilm"},
		library.Track{Path: "ytm:s2", Video: "s2", Title: "B", Artist: "Two, Three", Album: "Film", AlbumID: "MPREfilm"})
	a.refresh()
	a.lib.Like(a.videoIDs["s1"], a.videoIDs["s2"])
	a.refresh()
	a.openGroupOf("Album", "Film", "Two, Three")
	if a.filter == nil || len(a.filter.ids) != 2 {
		t.Fatalf("the soundtrack is split: %+v", a.filter)
	}
	a.filter, a.page = nil, pageHome

	tt := ui.NewTester(a.view, 1028, 809)
	click(t, tt, "Library")
	tt.Frame()
	for _, want := range []string{"1502 songs", "A"} {
		if !tt.HasText(want) {
			t.Fatalf("library is missing %q: %v", want, tt.Texts())
		}
	}
	// Nothing is wider than the window.
	if at, ok := tt.Find("Add music"); !ok || at.X+at.W > 1028 {
		t.Fatalf("the header does not fit: %+v", at)
	}
	click(t, tt, "Albums")
	tt.Frame()
	if !tt.HasText("Album 0") {
		t.Fatal("no albums listed")
	}
	click(t, tt, "Home")
	tt.Frame()
	if !tt.HasText("Speed dial") && !tt.HasText("Recommended for today") {
		t.Fatalf("home shows none of it: %v", tt.Texts())
	}
}

// The Library's controls: sort by a heading, narrow by typing, and play what
// is then listed.
func TestSongListControls(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Library")
	length := func(id int) float64 { track, _ := a.track(id); return track.Seconds }
	click(t, tt, "Length")
	if ids := a.tabIDs(); length(ids[0]) > length(ids[1]) {
		t.Fatal("not the shortest first")
	}
	click(t, tt, "Length")
	if ids := a.tabIDs(); length(ids[0]) < length(ids[1]) || !a.lib.Settings().SortDown {
		t.Fatal("a second click must turn the order around")
	}
	click(t, tt, "Filter this list")
	tt.Type("amber")
	tt.Frame()
	shown := a.matching(a.tabIDs())
	if len(shown) == 0 || len(shown) >= len(a.lists.all) {
		t.Fatalf("filtered to %d of %d", len(shown), len(a.lists.all))
	}
	if player.Loaded() {
		t.Fatal("typing must not start playback")
	}
	click(t, tt, "Play")
	if !slices.Equal(a.queue[:len(shown)], shown) || a.current != shown[0] {
		t.Fatalf("queued %d of %d", len(a.queue), len(shown))
	}
	click(t, tt, "Clear filter")
	click(t, tt, "Albums")
	if a.listFilter != "" || a.tab != tabAlbums {
		t.Fatal("changing tab")
	}
}

// The full player shows the cover and the words, or only one of them.
func TestThePlayersViews(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Open the player")
	frames(tt, time.Second)
	click(t, tt, "Cover only")
	frames(tt, time.Second)
	if _, ok := tt.Find("Up next"); ok || a.fx.view != viewCover {
		t.Fatal("the words are still there")
	}
	click(t, tt, "Lyrics only")
	frames(tt, time.Second)
	// The one cover has travelled to a small place beside the title.
	if at, ok := tt.Find("Back to the cover"); !ok || at.W > thumbSide+1 {
		t.Fatalf("no small cover: %v %+v", ok, at)
	}
	click(t, tt, "Split view")
	click(t, tt, "Up next")
	if !a.panelQueue {
		t.Fatal("no queue")
	}
	click(t, tt, "Full screen")
	tt.Frame()
	if !a.fx.fullScreen {
		t.Fatal("not full screen")
	}
	// Escape leaves full screen first, then the player.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.fx.fullScreen || a.now.closing {
		t.Fatal("escape")
	}
}

// A wide screen must be filled by the large covers, and they must go round.
func TestTheLargeCoversFillAWideScreen(t *testing.T) {
	var all, favourites []int
	for i := range 200 {
		all = append(all, i+1)
		if i < 5 {
			favourites = append(favourites, i+1)
		}
	}
	got := featuredOf(favourites, all, 100)
	if len(got) != featuredCount || !slices.Equal(got[:5], favourites) {
		t.Fatalf("%d: %v", len(got), got)
	}
	seen := map[int]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatal("repeated")
		}
		seen[id] = true
	}
}
