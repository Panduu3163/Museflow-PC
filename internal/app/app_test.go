package app

import (
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/artwork"
	"museflow/internal/library"
	audio "museflow/internal/player"
)

// silent is a Player that makes no sound.
type silent struct {
	path           string
	loaded, paused bool
	at             time.Duration
	done           bool
	fault          error
	sound          audio.Sound
	faded          time.Duration
	ahead          string
}

func (p *silent) Play(path string, at time.Duration, paused bool) error {
	if filepath.Base(path) == "broken.mp3" {
		return errors.New("the file is missing")
	}
	p.path, p.at, p.paused, p.loaded, p.done = path, at, paused, true, false
	return nil
}
func (p *silent) Level() float32 { return 0.4 }
func (p *silent) Preload(path string) error {
	p.ahead = path
	return nil
}
func (p *silent) Stop()                   { p.loaded = false }
func (p *silent) SetPaused(paused bool)   { p.paused = paused }
func (p *silent) SetVolume(float64)       {}
func (p *silent) Loaded() bool            { return p.loaded }
func (p *silent) Playing() bool           { return p.loaded && !p.paused }
func (p *silent) Position() time.Duration { return p.at }
func (p *silent) Ended() (bool, error)    { return p.done, p.fault }
func (p *silent) SetSound(s audio.Sound)  { p.sound = s }
func (p *silent) Fade(path string, over time.Duration) error {
	p.faded = over
	return p.Play(path, 0, false)
}

var songsFixture = []struct{ title, artist, album, cover string }{
	{"Velvet Hours", "The Quiet Lines", "Midnight Studies", "indie"},
	{"Tide Pools", "North of June", "Coastal Motion", "chill"},
	{"After the Rain", "Amber Fields", "Soft Focus", "romance"},
	{"Blue Orbit", "Satellite Bloom", "Distant Signals", "jazz"},
	{"Golden Haze", "Sundial", "Sunday Light", "pop"},
	{"Paper Moons", "Evening Atlas", "Small Worlds", "sleep"},
	{"Night Market", "Lantern Row", "City Hum", "hiphop"},
	{"Slow River", "Delta Choir", "Low Country", "classical"},
	{"First Light", "Amber Fields", "Soft Focus", "focus"},
	{"Open Road", "North of June", "Coastal Motion", "rock"},
	{"Festival", "Lantern Row", "City Hum", "party"},
	{"Monsoon", "Sundial", "Sunday Light", "bengali"},
}

// fixtureApp builds an app over a library of the fixture songs. With covers,
// real audio files carrying pictures are made so that the art pipeline runs.
func fixtureApp(t *testing.T, covers string) (*App, *silent) {
	t.Helper()
	registerFonts()
	dir := t.TempDir()
	lib, err := library.Open(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	ffmpeg, _ := exec.LookPath("ffmpeg")
	now := time.Now()
	for i, song := range songsFixture {
		path := filepath.Join(dir, "music", strconv.Itoa(i)+".mp3")
		if covers != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", "-i",
				filepath.Join(covers, song.cover+".jpg"), "-map", "0:a", "-map", "1:v", "-c:v", "copy",
				"-disposition:v", "attached_pic", path).CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
		lib.Put(library.Track{Path: path, Title: song.title, Artist: song.artist, Album: song.album,
			Seconds: 180 + float64(i*13), Added: now.Add(-time.Duration(i) * time.Hour)})
	}
	tracks := lib.Tracks()
	for i, track := range tracks {
		if i%3 == 0 {
			lib.ToggleLike(track.ID)
		}
		for range 10 - i%7 {
			lib.RecordPlay(track.ID, now.Add(-time.Duration(i)*time.Minute))
		}
	}
	art := artwork.New(filepath.Join(dir, "covers"), ffmpeg, artworkBudget, nil)
	player := &silent{}
	// Motion is turned off, so that a click acts on the screen it leads to at
	// once; TestPagesMoveAsTheAppDoes turns it on.
	settings := lib.Settings()
	settings.Look.Still = true
	lib.SetSettings(settings)
	a := newApp(lib, art, player)
	a.libraryFile = filepath.Join(dir, "library.json")
	// Wrapped is in season, for a listener of long standing, whatever today is.
	inSeason(a)
	// Saves run on their own goroutine and must finish before the folder goes.
	t.Cleanup(func() { a.work.Wait(); art.Close() })
	return a, player
}

// The rules are tried in this year, so the wait for 2027 is off in tests;
// TestWrappedStaysOffIn2026 puts it back.
func init() { wrappedFirstYear = 0 }

// inSeason puts the clock of Wrapped on 25 December.
func inSeason(a *App) {
	a.today = func() time.Time { return time.Date(time.Now().Year(), time.December, 25, 18, 0, 0, 0, time.Local) }
	st := a.lib.Settings()
	st.InstalledOn = "2020-01-01"
	a.lib.SetSettings(st)
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func TestScreensAndPlayback(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	for _, want := range []string{"MuseFlow", "Recommended for today", "Speed dial", "Recently added"} {
		if !tt.HasText(want) {
			t.Fatalf("home is missing %q", want)
		}
	}

	click(t, tt, "Library")
	for _, want := range []string{"LIKED", "YOUR SONGS", "Songs"} {
		if !tt.HasText(want) {
			t.Fatalf("library is missing %q", want)
		}
	}
	click(t, tt, "Like After the Rain")
	liked := 0
	for _, track := range a.tracks {
		if track.Liked {
			liked++
		}
	}
	if liked != 5 {
		t.Fatalf("liking a row: %d liked, want 5", liked)
	}

	click(t, tt, "Blue Orbit")
	current, _ := a.track(a.current)
	if current.Title != "Blue Orbit" || !player.Playing() {
		t.Fatalf("clicking a song played %q", current.Title)
	}
	click(t, tt, "Pause")
	if player.Playing() {
		t.Fatal("pause did not pause")
	}
	click(t, tt, "Next")
	if next, _ := a.track(a.current); next.Title == "Blue Orbit" {
		t.Fatal("next did not move on")
	}
	player.done = true
	before := a.current
	a.tick()
	if a.current == before {
		t.Fatal("the end of a song must start the next one")
	}
	player.done = false

	click(t, tt, "Open the player")
	tt.Advance(time.Second)
	if !tt.HasText("NOW PLAYING") || !tt.HasText("No lyrics for this song. Put a .lrc file with the same name beside it.") {
		t.Fatal("the full player did not open on its lyrics")
	}
	click(t, tt, "Up next")
	if !a.panelQueue {
		t.Fatal("the queue was not shown")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if a.now.open {
		t.Fatal("Escape did not close the player")
	}

	click(t, tt, "Albums")
	click(t, tt, "Soft Focus")
	if a.filter == nil || a.filter.name != "Soft Focus" || !tt.HasText("SOFT FOCUS") {
		t.Fatal("an album card did not open the album")
	}
	tt.Key(0, ui.KeyEscape)
	if a.filter != nil {
		t.Fatal("Escape did not leave the album")
	}

	click(t, tt, "Search")
	click(t, tt, "Search")
	a.query = "amber"
	tt.Frame()
	if got := len(a.results()); got != 2 {
		t.Fatalf("searching amber found %d songs", got)
	}

	click(t, tt, "Settings")
	click(t, tt, "Light")
	if !a.lib.Settings().Light {
		t.Fatal("the light theme was not chosen")
	}
}

func TestEmptyLibraryAsksForAFolder(t *testing.T) {
	registerFonts()
	lib, _ := library.Open(filepath.Join(t.TempDir(), "library.json"))
	art := artwork.New(t.TempDir(), "", artworkBudget, nil)
	t.Cleanup(art.Close)
	a := newApp(lib, art, &silent{})
	tt := ui.NewTester(a.view, 1000, 700)
	if !tt.HasText("Add music folder") {
		t.Fatal("an empty library must offer to add music")
	}
	tt.Key(0, ui.KeySpace) // nothing to play; must not crash
}

func TestMoreOpensAMenuAndLyricsFollowTheSong(t *testing.T) {
	a, player := fixtureApp(t, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "sung.mp3")
	words := "[00:01.00]first line\n[00:30.00]second line\n"
	if err := os.WriteFile(filepath.Join(dir, "sung.lrc"), []byte(words), 0o600); err != nil {
		t.Fatal(err)
	}
	a.lib.Put(library.Track{Path: path, Title: "Aaa Sung", Artist: "x", Seconds: 90})
	a.refresh()
	tt := ui.NewTester(a.view, 1280, 820)

	click(t, tt, "Library")
	queued := len(a.queue)
	click(t, tt, "More for Aaa Sung")
	if len(a.queue) != queued {
		t.Fatal("the more button must not change the queue by itself")
	}
	if items := tt.Menu(); !slices.Contains(items, "Add to queue") {
		t.Fatalf("the more button opened %v", items)
	}
	tt.Key(0, ui.KeyEscape)

	click(t, tt, "Aaa Sung")
	click(t, tt, "Open the player")
	tt.Advance(time.Second)
	click(t, tt, "second line")
	if player.at != 30*time.Second {
		t.Fatalf("clicking a line went to %v", player.at)
	}
}

func TestTheQueueAndPositionSurviveARestart(t *testing.T) {
	a, player := fixtureApp(t, "")
	a.playList(a.lists.all, 2)
	player.at = 40 * time.Second
	a.work.Wait()
	a.shutdown()
	want, queued := a.current, len(a.queue)

	lib, err := library.Open(a.libraryFile)
	if err != nil {
		t.Fatal(err)
	}
	again := &silent{}
	b := newApp(lib, nil, again)
	t.Cleanup(b.work.Wait)
	if b.current != want || len(b.queue) != queued || again.Loaded() || b.position() != 40 {
		t.Fatalf("restored song %d of %d at %v", b.current, len(b.queue), b.position())
	}
	plays, _ := b.track(want)
	b.toggle()
	if !again.Playing() || again.at != 40*time.Second {
		t.Fatalf("play carried on at %v", again.at)
	}
	if after, _ := b.track(want); after.Plays != plays.Plays {
		t.Fatal("carrying on must not count as another play")
	}
}

func TestPlaylistsFromMenuToScreen(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Library")

	click(t, tt, "New playlist")
	tt.Type("Road trip")
	click(t, tt, "Create")
	if a.filter == nil || a.filter.name != "Road trip" || !tt.HasText("ROAD TRIP") {
		t.Fatal("a new playlist must open")
	}
	if !tt.HasText("This playlist is empty. Use “Add to playlist” on any song.") {
		t.Fatal("an empty playlist must say what to do")
	}
	id := a.filter.id

	a.lib.AddToPlaylist(id, a.lists.all[0], a.lists.all[1], a.lists.all[2])
	a.changed()
	tt.Frame()
	first, _ := a.track(a.lists.all[0])
	click(t, tt, "More for "+first.Title)
	if err := tt.ChooseMenuItem("Move down"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.filter.ids[1] != first.ID {
		t.Fatalf("move down left the order %v", a.filter.ids)
	}
	click(t, tt, "Play")
	// The playlist leads; the other songs on this PC carry it on.
	if a.current != a.filter.ids[0] || !slices.Equal(a.queue[:3], a.filter.ids) || len(a.queue) != queueCap || !player.Playing() {
		t.Fatal("play must queue the playlist")
	}
	click(t, tt, "More for "+first.Title)
	if err := tt.ChooseMenuItem("Remove from this playlist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.filter.ids) != 2 {
		t.Fatalf("remove left %d songs", len(a.filter.ids))
	}

	click(t, tt, "Delete playlist")
	click(t, tt, "Delete")
	if len(a.lib.Playlists()) != 0 || a.filter != nil {
		t.Fatal("the playlist must be gone")
	}
}

func TestSoundChangesReachThePlayerAndKeepThePlace(t *testing.T) {
	a, player := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	player.at = 30 * time.Second
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "More controls")
	if err := tt.ChooseMenuItem("Sound and sleep timer"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click(t, tt, "Bass boost")
	if player.sound.Gains != audio.Presets[1].Gains || player.at != 30*time.Second || !player.Playing() {
		t.Fatalf("bass boost: %v at %v", player.sound.Gains, player.at)
	}
	click(t, tt, "1.5×")
	click(t, tt, "6 s")
	click(t, tt, "End of song")
	settings := a.lib.Settings()
	if settings.Speed != 1.5 || settings.Crossfade != 6 || !a.sleepAfterSong {
		t.Fatalf("got %+v, sleep %v", settings, a.sleepAfterSong)
	}
	// The key that plays and pauses belongs to the dialog while it is open.
	click(t, tt, "Done")
	if a.soundOpen {
		t.Fatal("Done must close the sound dialog")
	}

	// Asleep after this song: its end stops instead of moving on.
	before := a.current
	player.done = true
	a.tick()
	if a.current != before || player.Loaded() || a.sleepAfterSong {
		t.Fatal("the sleep timer must stop after the song")
	}
}

func TestSleepTimerAndCrossfade(t *testing.T) {
	a, player := fixtureApp(t, "")
	// Run here: this app has no window thread to hand the result back to.
	a.spawn = func(fn func()) { fn() }
	a.playList(a.lists.all, 0)
	first, _ := a.track(a.current)
	a.setCrossfade(6)
	player.at = time.Duration((first.Seconds - 20) * float64(time.Second))
	a.tick()
	if a.current != first.ID {
		t.Fatal("faded too early")
	}
	player.at = time.Duration((first.Seconds - 5) * float64(time.Second))
	a.tick()
	if a.current != a.queue[1] || player.faded != 5*time.Second {
		t.Fatalf("no crossfade: faded %v", player.faded)
	}

	a.sleepFor(15 * time.Minute)
	a.tick()
	if !player.Playing() {
		t.Fatal("the timer has not run out yet")
	}
	a.sleepUntil = time.Now().Add(-time.Second)
	a.tick()
	if player.Playing() {
		t.Fatal("the sleep timer did not pause")
	}
}

func TestDroppedFilesAndRemovedFolders(t *testing.T) {
	a, _ := fixtureApp(t, "")
	dir := t.TempDir()
	list := filepath.Join(dir, "mine.m3u")
	first, _ := a.track(a.lists.all[0])
	if err := os.WriteFile(list, []byte(first.Path+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1280, 820)
	if !tt.DragFiles(600, 400) || !tt.HasText("Songs, folders and .m3u playlists") {
		t.Fatal("dragging files over the window must say what a drop does")
	}
	// The notice must not itself get in the way while the drag goes on.
	for range 3 {
		if !tt.DragFiles(600, 400) {
			t.Fatal("the drag was lost over the notice")
		}
	}
	tt.DropFiles(600, 400, list)
	tt.Frame()
	if a.filter == nil || a.filter.name != "mine" || len(a.filter.ids) != 1 {
		t.Fatal("a dropped playlist must be imported and opened")
	}

	music := filepath.Join(dir, "music")
	if err := os.Mkdir(music, 0o700); err != nil {
		t.Fatal(err)
	}
	if taken := tt.DropFiles(600, 400, music); !taken {
		t.Fatal("the window did not take the folder")
	}
	a.work.Wait()
	if !slices.Contains(a.lib.Folders(), music) {
		t.Fatalf("a dropped folder must be added: %q not in %q (message %q)", music, a.lib.Folders(), a.message)
	}

	// Songs that leave the library leave the queue too.
	a.playList(a.lists.all, 2)
	current := a.current
	a.lib.RemoveFolder(filepath.Dir(first.Path))
	a.refresh()
	if len(a.queue) != 0 || a.current != 0 || current == 0 {
		t.Fatalf("queue still holds %d songs", len(a.queue))
	}
}

func TestMediaPanelIsToldOnlyWhatChanged(t *testing.T) {
	a, player := fixtureApp(t, "")
	if info, clear := a.media(); info != nil || clear {
		t.Fatal("nothing has played yet")
	}
	a.playList(a.lists.all, 0)
	info, _ := a.media()
	if info == nil || info.State != mygo.PlaybackPlaying || info.Duration == 0 {
		t.Fatalf("got %+v", info)
	}
	if info, _ := a.media(); info != nil {
		t.Fatal("told again without a change")
	}
	player.at = 90 * time.Second
	if info, _ := a.media(); info == nil || info.Position != 90*time.Second {
		t.Fatal("a seek must be told")
	}
	a.command(mygo.MediaPause, 0)
	if info, _ := a.media(); info == nil || info.State != mygo.PlaybackPaused {
		t.Fatal("a pause must be told")
	}
	before := a.current
	a.command(mygo.MediaNext, 0)
	if a.current == before || !player.Playing() {
		t.Fatal("the next key must move on")
	}
}

func TestPressingTwiceDoesNotPauseWhatItStarted(t *testing.T) {
	a, player := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)

	// A home card, pressed again however much later, keeps playing.
	first, _ := a.track(a.tasteNow().favourites[0])
	click(t, tt, first.Title)
	a.started = time.Now().Add(-time.Minute)
	click(t, tt, first.Title)
	if !player.Playing() {
		t.Fatal("a card must never pause")
	}

	// A double click on a song's row plays it; a later press pauses. The song
	// is one near the top of the list, other than the one playing.
	click(t, tt, "Library")
	row, _ := a.track(a.lists.all[0])
	if row.ID == a.current {
		row, _ = a.track(a.lists.all[1])
	}
	click(t, tt, row.Title)
	a.started = time.Now() // a quick second press, however slow the machine
	click(t, tt, row.Title)
	if a.current != row.ID || !player.Playing() {
		t.Fatal("a double click must leave the song playing")
	}
	a.started = time.Now().Add(-time.Second)
	click(t, tt, row.Title)
	if player.Playing() {
		t.Fatal("a later press on the playing row must pause")
	}
}

func TestQueueEditingAndSorting(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	// Without the repeats that fill a small library up to the cap.
	a.setQueue(a.queueEntries()[:len(a.lists.all)])
	ids := slices.Clone(a.queue)
	a.moveQueued(1, 1)
	a.removeQueued(3)
	a.removeQueued(0) // the playing song stays
	if a.queue[1] != ids[2] || a.queue[2] != ids[1] || a.queue[3] != ids[4] || a.queue[0] != ids[0] {
		t.Fatalf("queue is %v", a.queue)
	}

	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Up next")
	tt.Advance(time.Second)
	next, _ := a.track(a.queue[1])
	click(t, tt, "Queue options for "+next.Title)
	if err := tt.ChooseMenuItem("Remove from queue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if slices.Contains(a.queue, next.ID) {
		t.Fatal("the song was not removed")
	}
	click(t, tt, "Clear")
	click(t, tt, "Clear queue")
	if len(a.queue) != 1 || !tt.HasText("Nothing else is queued.") {
		t.Fatalf("clear left %d", len(a.queue))
	}
	click(t, tt, "Close the player")
	tt.Advance(time.Second)

	click(t, tt, "Library")
	click(t, tt, "Length")
	for i := 1; i < len(a.lists.all); i++ {
		before, _ := a.track(a.lists.all[i-1])
		after, _ := a.track(a.lists.all[i])
		if before.Seconds > after.Seconds {
			t.Fatal("songs are not in order of length")
		}
	}
}

func TestMiniPlayer(t *testing.T) {
	a, player := fixtureApp(t, "")
	opened, returned := 0, 0
	a.mini.open = func() { opened++ }
	a.mini.back = func() { returned++ }
	empty := ui.NewTester(a.miniView, miniWidth, miniHeight)
	if !empty.HasText("Nothing is playing.") {
		t.Fatal("an idle mini player must say so")
	}
	a.playList(a.lists.all, 0)
	main := ui.NewTester(a.view, 1280, 820)
	click(t, main, "More controls")
	if err := main.ChooseMenuItem("Mini player"); err != nil {
		t.Fatal(err)
	}
	if opened != 1 {
		t.Fatal("the button did not open the mini player")
	}
	tt := ui.NewTester(a.miniView, miniWidth, miniHeight)
	now, _ := a.track(a.current)
	if !tt.HasText(now.Title) {
		t.Fatal("the song is not shown")
	}
	click(t, tt, "Pause")
	if player.Playing() {
		t.Fatal("pause did not pause")
	}
	tt.Key(0, ui.KeySpace)
	if !player.Playing() {
		t.Fatal("space did not resume")
	}
	click(t, tt, "Next")
	if a.current == now.ID {
		t.Fatal("next did not move on")
	}
	click(t, tt, "Back to the app")
	if returned != 1 {
		t.Fatal("there is no way back")
	}
}

func TestReplayTellsTheYear(t *testing.T) {
	a, player := fixtureApp(t, "")
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, time.Local)
	for _, p := range []struct {
		track, daysAgo, hour int
	}{{1, 0, 21}, {1, 1, 21}, {1, 2, 21}, {2, 2, 9}, {2, 2, 21}, {3, 40, 7}, {3, 400, 7}} {
		at := now.AddDate(0, 0, -p.daysAgo)
		a.lib.RecordPlay(p.track, time.Date(at.Year(), at.Month(), at.Day(), p.hour, 0, 0, 0, time.Local))
		a.lib.AddListened(p.track, 120)
	}
	a.refresh()
	got := a.recapOf(a.lib.History(), now)
	// The fixture's own plays are of today, so they count too.
	if got.label != "2026" || got.streak < 3 || got.inDay == 0 || got.found.minutes < 11 {
		t.Fatalf("got %+v", got)
	}
	if only := a.recapOf(a.lib.History()[:0], now); only.label != "all time" {
		t.Fatalf("an empty year gives %q", only.label)
	}
	if grouped(1234567) != "1,234,567" || hourName(21) != "9 in the evening" || hourName(0) != "midnight" {
		t.Fatal("numbers or hours are written wrongly")
	}

	tt := ui.NewTester(a.view, 1280, 820)
	a.openStats(false)
	tt.Frame()
	click(t, tt, "Wrapped")
	if !a.replay.open || !tt.HasText("YOUR YEAR IN ORBIT") {
		t.Fatal("Replay did not open")
	}
	playing := player.Playing()
	tt.Key(0, ui.KeySpace)
	if a.replay.chapter != 1 || player.Playing() != playing {
		t.Fatal("space must turn the card and leave playback alone")
	}
	tt.Key(0, ui.KeyLeft)
	for range len(a.replay.cards) {
		tt.Key(0, ui.KeyRight)
		tt.Advance(time.Second)
	}
	tt.Frame()
	if a.replay.chapter != len(a.replay.cards)-1 || !tt.HasText("Watch again") {
		t.Fatalf("ended on card %d of %d", a.replay.chapter+1, len(a.replay.cards))
	}
	click(t, tt, "Play your top songs")
	if a.replay.open || !player.Playing() {
		t.Fatal("playing the top songs must close Replay and play")
	}
	a.openReplay()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if a.replay.open {
		t.Fatal("Escape did not close Replay")
	}
}

func TestAPlayUpdatesTheListsAsARebuildWould(t *testing.T) {
	a, _ := fixtureApp(t, "")
	for _, i := range []int{3, 7, 3, 0, 3} {
		a.playList(a.lists.all, i)
	}
	a.work.Wait()
	played, top := slices.Clone(a.lists.played), slices.Clone(a.lists.top)
	a.refresh()
	if !slices.Equal(played, a.lists.played) || !slices.Equal(top, a.lists.top) {
		t.Fatalf("played %v want %v\ntop %v want %v", played, a.lists.played, top, a.lists.top)
	}
}

func TestStatsAreCountedAgainOnlyWhenSomethingChanged(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.openStats(false)
	a.stats.period = 3
	now := time.Now()
	before := a.periodSummary(now)
	a.playList(a.lists.all, 0)
	a.work.Wait()
	if after := a.periodSummary(now); after.plays != before.plays+1 {
		t.Fatalf("a new play was not counted: %d then %d", before.plays, after.plays)
	}
	rows := len(a.historyRows(now))
	a.playList(a.lists.all, 1)
	a.work.Wait()
	if len(a.historyRows(now)) != rows+1 {
		t.Fatal("a new play is missing from the history")
	}
	a.lib.ClearHistory()
	a.changed()
	if a.periodSummary(now).plays != 0 || len(a.historyRows(now)) != 0 {
		t.Fatal("cleared history is still shown")
	}
	a.work.Wait()
}

func TestAFileThatCannotPlayIsReported(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.lib.Put(library.Track{Path: filepath.Join(t.TempDir(), "broken.mp3"), Title: "Broken", Artist: "x"})
	a.refresh()
	for _, id := range a.lists.all {
		if track, _ := a.track(id); track.Title == "Broken" {
			a.playList([]int{id}, 0)
		}
	}
	if a.message == "" {
		t.Fatal("the failure must be shown")
	}
}

// Writes pictures of the main screens. Set MUSEFLOW_SNAPSHOTS to a folder and
// MUSEFLOW_COVERS to a folder of .jpg pictures named as in the fixtures.
func TestSnapshots(t *testing.T) {
	out, covers := os.Getenv("MUSEFLOW_SNAPSHOTS"), os.Getenv("MUSEFLOW_COVERS")
	if out == "" || covers == "" {
		t.Skip("set MUSEFLOW_SNAPSHOTS and MUSEFLOW_COVERS")
	}
	a, player := fixtureApp(t, covers)
	tt := ui.NewTester(a.view, 1280, 820)
	shot := func(name string) {
		for range 200 {
			tt.Advance(time.Second)
			tt.Frame()
			if !a.art.Waiting() {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		tt.Advance(time.Second)
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	shot("1-home")
	click(t, tt, "Library")
	shot("2-library")
	click(t, tt, "Albums")
	shot("3-albums")
	click(t, tt, "Soft Focus")
	shot("4-album")
	words := "[00:05.00]Streetlights hum a slower tune\n[00:30.00]We walk until the rain lets go\n" +
		"[00:58.00]And every window keeps a light\n[01:20.00]I hold the evening like a song\n[01:45.00]Stay a little, stay a while\n"
	for _, track := range a.tracks {
		if track.Title == "After the Rain" {
			lrc := strings.TrimSuffix(track.Path, ".mp3") + ".lrc"
			if err := os.WriteFile(lrc, []byte(words), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	click(t, tt, "Play")
	player.at = 62 * time.Second
	click(t, tt, "Home")
	shot("5-home-playing")
	click(t, tt, "Open the player")
	shot("6-now-playing")
	click(t, tt, "Close the player")
	tt.Advance(time.Second)
	click(t, tt, "Settings")
	click(t, tt, "Light")
	click(t, tt, "Home")
	shot("7-home-light")
	click(t, tt, "Settings")
	click(t, tt, "Dark")
	shot("8-settings")
	a.openSound()
	tt.Frame()
	click(t, tt, "Bass boost")
	shot("9-sound")
	click(t, tt, "Done")

	road := a.lib.CreatePlaylist("Night drive")
	a.lib.AddToPlaylist(road, a.lists.all[1], a.lists.all[3], a.lists.all[6], a.lists.all[8])
	a.lib.CreatePlaylist("Sunday")
	a.changed()
	click(t, tt, "Library")
	a.filter = nil
	a.tab = tabPlaylists
	shot("10-playlists")
	a.openPlaylist(road)
	shot("11-playlist")
	tt.DragFiles(600, 400)
	shot("12-drop")
}
