// Package app is the window: its state, its actions and its views.
package app

import (
	"cmp"
	"context"
	"errors"
	"hash/fnv"
	"log"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/artwork"
	"museflow/internal/library"
	"museflow/internal/lyrics"
	audio "museflow/internal/player"
	"museflow/internal/songcache"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Player is what the app needs from the audio engine; tests give a silent one.
type Player interface {
	Play(path string, at time.Duration, paused bool) error
	Stop()
	SetPaused(paused bool)
	SetVolume(v float64)
	Loaded() bool
	Playing() bool
	Position() time.Duration
	Ended() (bool, error)
	SetSound(s audio.Sound)
	Fade(path string, over time.Duration) error
	// Preload makes the song that follows ready; "" forgets it.
	Preload(path string) error
	// Level is how loud what is heard now is, from 0 to 1.
	Level() float32
}

type page int

const (
	pageHome page = iota
	pageSearch
	pageLibrary
	pageSettings
	pageWeb
	pageCharts
	pageDrops
	pageStats
	pageImport
)

type libraryTab int

const (
	tabSongs libraryTab = iota
	tabAlbums
	tabArtists
	tabLiked
	tabRecent
	tabTop
	tabPlaylists
	tabDownloads
	tabAccount
	tabFollowing
)

// group is an album, an artist or a playlist with its tracks. id is set for
// playlists.
type group struct {
	name, detail string
	ids          []int
	id           int
}

// shelves are the lists derived from the library. They are rebuilt when the
// library changes, never while drawing a frame.
type shelves struct {
	all, recent, played, top, liked, picks []int
	// onPC and online split all by whether a song plays without the internet.
	onPC, online               []int
	albums, artists, playlists []group
	downloads                  []int
	followed                   []library.Artist
	savedAlbums                []library.Album
}

type repeat int

const (
	repeatOff repeat = iota
	repeatAll
	repeatOne
)

// App holds the state of the window. The view and the actions run on the UI
// thread; background work posts back through update.
type App struct {
	lib     *library.Library
	art     *artwork.Cache
	player  Player
	ffprobe string
	ffmpeg  string
	// libraryFile is where lib is saved; tests reopen it.
	libraryFile string
	win         *mygo.Window

	// update runs fn on the UI thread and draws again; onMain does not draw.
	update func(fn func())
	onMain func(fn func())

	tracks []library.Track
	byID   map[int]int
	lists  shelves

	page page
	tab  libraryTab
	// listFilter narrows the list on screen to what is typed.
	listFilter string
	filtered   struct {
		key string
		ids []int
	}
	// shownFrom narrows the Songs tab: everything, on this PC or online.
	shownFrom int
	filter    *group // an opened album or artist, nil otherwise
	kind      string
	chip      int
	query     string
	found     []int
	searchQ   string

	queue   []int
	index   int
	current int
	shuffle bool
	repeat  repeat
	volume  float64
	muted   bool

	prompt    prompt
	soundOpen bool
	tones     [3]struct {
		value  float64
		active bool
	}
	bands [10]struct {
		value  float64
		active bool
	}
	sleepUntil     time.Time
	sleepMinutes   int
	sleepAfterSong bool

	shown announced

	upd   updateState
	intro welcomeState
	// inLibrary is what the library's list remembers between frames.
	inLibrary libraryState
	// adding is the box a playlist is pasted into, sharing how one is sent.
	adding  addingState
	sharing sharingState
	// notesOpen shows what this version changed; photo is the developer's.
	notesOpen bool
	photo     *ui.Bitmap

	message  string
	messaged time.Time
	scanning string
	scan     context.CancelFunc
	// again asks for another scan once the running one ends.
	again    bool
	watching bool
	watchers map[string]context.CancelFunc
	work     sync.WaitGroup

	now struct {
		// risen is when the player has reached the top and covers the page.
		open, closing, entered, risen bool
	}
	seek struct {
		value  float64
		active bool
	}
	volumeDraft float64

	// resume is where the current song starts when it is not loaded yet.
	resume     float64
	started    time.Time
	remembered time.Time

	onlineState
	feed, mood loaded[ytm.Page]
	find       searchState
	charts     chartState
	drops      dropState
	stats      statsState
	generation int // counts refreshes of the library
	account    accountState
	mini       miniState
	replay     replayState
	// yearly is the signed-in account's year, for Wrapped; today is the
	// clock its season goes by.
	yearly accountYear
	backup backupState
	// orders are the day's shuffles, kept until something changes.
	orders map[string]dayOrder
	// slides are the names that slide because they do not fit.
	slides map[string]*slideState
	// review are the songs an import was not sure of.
	review  reviewState
	today   func() time.Time
	imports importState
	phone   phoneState
	fx      effects
	mixed   mixCache
	home_   personal
	chrome  chromeState
	// ticked is when tick last ran, for counting time listened.
	ticked   time.Time
	pages    []*webPage
	cameFrom page
	// spawn runs fn apart from the UI thread.
	spawn func(fn func())

	// lyricsNow are the current song's lyrics; line is the one last scrolled to.
	lyricsNow struct {
		id      int
		loading bool
		lyrics  lyrics.Lyrics
		line    int
		// scrolled is when the view was last moved to the sung line.
		scrolled time.Time
	}
	// under is what is written beneath the lyric lines on screen.
	under underState
	// translate and keys reach the translation service; either being nil
	// leaves lyrics untranslated.
	translate func(ctx context.Context, service lyrics.Translator, key string, lines []string, ask lyrics.Ask) ([]string, error)
	keys      func(service string) vault
	// credits are the artists looked up for online songs that came without
	// them, by video.
	credits map[string][]library.Credit
	// kept holds copies of played songs; keeping while one is being fetched,
	// keptTried those already asked for, and the rest what Settings shows.
	kept        *songcache.Cache
	keeping     bool
	stopKeeping context.CancelFunc
	keptTried   map[string]bool
	keptAt      time.Time
	keptSongs   int
	keptBytes   int64
	// openPath shows a folder in the file manager.
	openPath func(path string) error
	// traces and problems are what Playback details show, by video, and
	// playingFrom where the song's audio is read from.
	traces      map[string]ytm.Stream
	problems    map[string]string
	playingFrom string
	// playingSource is the file or address it is read from.
	playingSource string
	desktop       desktop
	lastfm        scrobbling
	discord       discordStatus
	control       control
	// sheet is where the page lies in the window, as last painted.
	sheet      ui.Rect
	menuLooks  map[menuThemeKey]*ui.Theme
	tray       trayPlayer
	bulk       bulk
	outputs    outputs
	allPresets bool
	help       help
	// rebinding is the action whose shortcut is waiting to be pressed.
	rebinding string
	// ai is what YouTube said about songs, by video ID; aiAsked is what it is
	// being asked about, and aiSkips how many were passed over in a row.
	ai      map[string]bool
	aiAsked map[string]bool
	aiSkips int
	// systemDark is Windows' own setting, followed while the theme is System.
	systemDark bool
	// tool is the copy of yt-dlp beside the app.
	tool toolState
	// homeFile keeps Home's rows from the internet between runs.
	homeFile  string
	homeSaved homeStamp
	// fault is what stopped the screen being drawn, until it is left behind.
	fault *fault
	// details is the dialog about where the song playing comes from.
	details struct{ open bool }
	// keepAwake holds the display on until the function it returns is called.
	keepAwake func(reason string) func()
	// openURL shows a page in the user's browser.
	openURL    func(address string) error
	panelQueue bool

	// The Home banner's own clock, which runs while it moves.
	banner struct{ at, last float64 }

	// The category of Settings shown, and what is searched for in them.
	settingsTab, settingsQuery string

	// The queue's slots say how each song came to be in it; origin what it
	// was started from; before is its order from before a shuffle.
	slots       []int
	before      []queued
	origin      int
	queueSeq    int
	filling     string // the song radio is being asked about
	topUp       bool   // a new queue has not been filled yet
	quiet       bool   // cleared: nothing more until asked
	failures    int    // songs in a row that would not play
	undo        *queueUndo
	lyricScroll *ui.ScrollState

	scroll      map[page]*ui.ScrollState
	shelfScroll map[string]*ui.ScrollState
	songs       ui.ListState
	queueList   ui.ListState
	focusSearch bool
	search      ui.Handle
	themeCache  map[themeKey]theme.Scheme
	uiTheme     *ui.Theme
	uiThemeKey  themeKey
}

// newApp builds the state over an open library.
func newApp(lib *library.Library, art *artwork.Cache, player Player) *App {
	if st := lib.Settings(); !st.VolumeCurve {
		// The same loudness sits further along the slider now.
		st.Volume, st.VolumeCurve = math.Cbrt(st.Volume), true
		lib.SetSettings(st)
	}
	a := &App{today: time.Now,
		lib: lib, art: art, player: player,
		update:      func(fn func()) { fn() },
		scroll:      map[page]*ui.ScrollState{},
		shelfScroll: map[string]*ui.ScrollState{},
		themeCache:  map[themeKey]theme.Scheme{},
		watchers:    map[string]context.CancelFunc{},
		volume:      lib.Settings().Volume,
	}
	a.onMain = func(fn func()) { a.update(fn) }
	player.SetVolume(a.volume)
	player.SetSound(a.sound())
	a.initOnline()
	a.refresh()
	a.restore()
	return a
}

// restore brings back the queue of the last run, without making a sound.
func (a *App) restore() {
	s := a.lib.Settings()
	if s.Index < 0 || s.Index >= len(s.Queue) {
		return
	}
	// Online songs that are not in the library were saved beside the queue;
	// they get new numbers.
	renamed := map[int]int{}
	for _, t := range s.QueueSongs {
		renamed[t.ID] = a.songID(ytm.Item{Kind: ytm.Song, VideoID: t.Video, Title: t.Title, Artist: t.Artist, Album: t.Album,
			Seconds: t.Seconds, Thumbnail: t.Art, ArtistID: t.ArtistID, AlbumID: t.AlbumID, Artists: itemCredits(t.Artists)})
	}
	number := func(id int) (int, bool) {
		if to, ok := renamed[id]; ok {
			return to, true
		}
		_, ok := a.track(id)
		return id, ok && id > 0
	}
	current, ok := number(s.Queue[s.Index])
	if !ok {
		return
	}
	var entries []queued
	for i, saved := range s.Queue {
		id, ok := number(saved)
		if !ok {
			continue
		}
		if i == s.Index {
			a.index = len(entries)
		}
		e := queued{id: id}
		if i < len(s.Slots) {
			e.slot = s.Slots[i]
		}
		entries = append(entries, e)
	}
	a.setQueue(entries)
	for _, saved := range s.Unshuffled {
		if id, ok := number(saved); ok {
			a.before = append(a.before, queued{id: id})
		}
	}
	a.shuffle, a.repeat, a.origin = s.Shuffle, repeat(s.Repeat), s.Origin
	a.current, a.resume = current, s.Position
}

// remember notes the queue and the position; save writes them out.
func (a *App) remember() {
	// What is tried from the check list leaves the kept queue as it was.
	if a.review.preview.on {
		return
	}
	s := a.lib.Settings()
	s.Queue, s.Index, s.Position = slices.Clone(a.queue), a.index, a.position()
	s.Slots, s.Shuffle, s.Repeat, s.Origin = slices.Clone(a.slots), a.shuffle, int(a.repeat), a.origin
	s.Unshuffled = nil
	for _, e := range a.before {
		s.Unshuffled = append(s.Unshuffled, e.id)
	}
	s.QueueSongs = nil
	for _, id := range a.queue {
		if t, ok := a.temp[id]; ok && id < 0 {
			s.QueueSongs = append(s.QueueSongs, t)
		}
	}
	a.lib.SetSettings(s)
	a.remembered = time.Now()
}

// position is how far into the current song listening is, in seconds.
func (a *App) position() float64 {
	if a.player.Loaded() {
		return a.player.Position().Seconds()
	}
	return a.resume
}

func (a *App) scrollFor(p page) *ui.ScrollState {
	if a.scroll[p] == nil {
		a.scroll[p] = &ui.ScrollState{}
	}
	return a.scroll[p]
}

func (a *App) track(id int) (library.Track, bool) {
	if id < 0 {
		t, ok := a.temp[id]
		return t, ok
	}
	i, ok := a.byID[id]
	if !ok {
		return library.Track{}, false
	}
	return a.tracks[i], true
}

// refresh takes a new copy of the library and rebuilds the derived lists.
func (a *App) refresh() {
	a.generation++
	a.mixed.mixes = nil
	a.tracks = a.lib.Tracks()
	a.byID = make(map[int]int, len(a.tracks))
	a.videoIDs = map[string]int{}
	for i, t := range a.tracks {
		a.byID[t.ID] = i
		if t.Video != "" {
			a.videoIDs[t.Video] = t.ID
		}
	}
	listed := a.lib.Playlists()
	kept := map[int]bool{}
	for _, p := range listed {
		for _, id := range p.Tracks {
			kept[id] = true
		}
	}
	a.lists = derive(a.tracks, kept, time.Now())
	a.lists.followed, a.lists.savedAlbums = a.lib.Artists(), a.lib.Albums()
	a.sortSongs()
	for _, p := range listed {
		g := group{name: p.Name, id: p.ID}
		for _, id := range p.Tracks {
			// A song whose file is gone is not listed.
			if _, ok := a.byID[id]; ok {
				g.ids = append(g.ids, id)
			}
		}
		a.lists.playlists = append(a.lists.playlists, g)
	}
	if a.filter != nil {
		// Keep an opened album or artist in step with the library.
		groups := a.lists.albums
		switch a.kind {
		case "Artist":
			groups = a.lists.artists
		case "Playlist":
			groups = a.lists.playlists
		}
		i := slices.IndexFunc(groups, func(g group) bool {
			if a.kind == "Playlist" {
				return g.id == a.filter.id
			}
			return g.name == a.filter.name && g.detail == a.filter.detail
		})
		if i < 0 {
			a.filter = nil
		} else {
			a.filter = &groups[i]
		}
	}
	a.searchQ = "\x00" // search again
	a.pruneQueue()
}

// notePlay brings the lists up to date after a play, which changes only what
// was played lately and most. Sorting the whole library again would stall the
// window as each song starts.
func (a *App) notePlay(id int, at time.Time) {
	i, ok := a.byID[id]
	if !ok {
		return
	}
	a.tracks[i].Plays++
	a.tracks[i].LastPlayed = at
	a.lists.played, a.lists.top = playedLists(a.tracks)
}

// playedLists are the songs played, the latest first and the most first.
func playedLists(tracks []library.Track) (played, top []int) {
	var heard []library.Track
	for _, t := range tracks {
		if t.Plays > 0 {
			heard = append(heard, t)
		}
	}
	ids := func(order func(x, y library.Track) int) []int {
		sorted := slices.Clone(heard)
		slices.SortStableFunc(sorted, order)
		out := make([]int, len(sorted))
		for i, t := range sorted {
			out[i] = t.ID
		}
		return out
	}
	return ids(func(x, y library.Track) int { return y.LastPlayed.Compare(x.LastPlayed) }),
		ids(func(x, y library.Track) int { return cmp.Compare(y.Plays, x.Plays) })
}

// pruneQueue forgets queued songs that are no longer in the library.
func (a *App) pruneQueue() {
	kept, index := a.queue[:0], 0
	for i, id := range a.queue {
		if _, ok := a.track(id); !ok {
			continue
		}
		if i < a.index {
			index++
		}
		kept = append(kept, id)
	}
	a.queue, a.index = kept, max(0, min(index, len(kept)-1))
	a.slots = a.slots[:min(len(a.slots), len(kept))]
	if _, ok := a.track(a.current); !ok && a.current != 0 {
		a.player.Stop()
		a.current, a.resume, a.now.open = 0, 0, false
	}
}

// derive makes the lists. The listener's songs, albums and artists are what
// they kept: files and downloads, liked songs and the songs in playlists,
// whether these came from here, an account or the phone. An online song that
// was only played is found under Recent and Top.
func derive(tracks []library.Track, inPlaylist map[int]bool, today time.Time) shelves {
	var s shelves
	ids := func(keep func(library.Track) bool, order func(x, y library.Track) int) []int {
		var picked []library.Track
		for _, t := range tracks {
			if keep(t) {
				picked = append(picked, t)
			}
		}
		slices.SortStableFunc(picked, order)
		out := make([]int, len(picked))
		for i, t := range picked {
			out[i] = t.ID
		}
		return out
	}
	every := func(t library.Track) bool { return t.OnThisPC() || t.Liked || inPlaylist[t.ID] }
	byTitle := func(x, y library.Track) int {
		return cmp.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title))
	}
	s.all = ids(every, byTitle)
	s.recent = ids(every, func(x, y library.Track) int { return y.Added.Compare(x.Added) })
	s.onPC = ids(library.Track.OnThisPC, byTitle)
	s.online = ids(func(t library.Track) bool { return !t.OnThisPC() && every(t) }, byTitle)
	s.played, s.top = playedLists(tracks)
	s.liked = ids(func(t library.Track) bool { return t.Liked }, byTitle)
	s.downloads = downloads(tracks)

	// "Recommended" is a pick that changes once a day, not on every draw.
	day := strconv.Itoa(today.Year()*400 + today.YearDay())
	rank := func(id int) uint32 {
		h := fnv.New32a()
		h.Write([]byte(day + ":" + strconv.Itoa(id)))
		return h.Sum32()
	}
	s.picks = ids(every, func(x, y library.Track) int { return cmp.Compare(rank(x.ID), rank(y.ID)) })
	s.picks = s.picks[:min(6, len(s.picks))]

	groups := func(of func(library.Track) (key, name, detail string)) []group {
		index := map[string]int{}
		var out []group
		for _, t := range tracks {
			key, name, detail := of(t)
			if name == "" || name == "Unknown artist" || !every(t) {
				continue
			}
			i, ok := index[key]
			if !ok {
				i = len(out)
				index[key] = i
				out = append(out, group{name: name, detail: detail})
			}
			out[i].ids = append(out[i].ids, t.ID)
		}
		slices.SortStableFunc(out, func(x, y group) int {
			return cmp.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
		})
		return out
	}
	// An online album is known by its id, so that songs with different singers
	// stay together.
	s.albums = groups(func(t library.Track) (string, string, string) {
		if t.AlbumID != "" {
			return t.AlbumID, t.Album, t.Artist
		}
		return strings.ToLower(t.Album + "\x00" + t.Artist), t.Album, t.Artist
	})
	// A song with several artists is under each of them.
	var each []library.Track
	for _, t := range tracks {
		for _, credit := range t.Credits() {
			one := t
			one.Artist = credit.Name
			each = append(each, one)
		}
	}
	all := tracks
	tracks = each
	s.artists = groups(func(t library.Track) (string, string, string) {
		return strings.ToLower(t.Artist), t.Artist, ""
	})
	tracks = all
	return s
}

var sortOrders = []struct{ key, label string }{
	{"", "Title"}, {"artist", "Artist"}, {"album", "Album"}, {"length", "Length"}, {"added", "Recently added"},
}

// sortSongs puts the song lists, which derive makes by title, in the chosen
// order and direction.
func (a *App) sortSongs() {
	settings := a.lib.Settings()
	order := settings.Sort
	lower := strings.ToLower
	for _, list := range [][]int{a.lists.all, a.lists.onPC, a.lists.online, a.lists.liked, a.lists.downloads} {
		if order != "" {
			slices.SortStableFunc(list, func(x, y int) int {
				l, r := a.tracks[a.byID[x]], a.tracks[a.byID[y]]
				switch order {
				case "artist":
					return cmp.Or(cmp.Compare(lower(l.Artist), lower(r.Artist)), cmp.Compare(lower(l.Album), lower(r.Album)))
				case "album":
					return cmp.Compare(lower(l.Album), lower(r.Album))
				case "length":
					return cmp.Compare(l.Seconds, r.Seconds)
				case "added":
					return r.Added.Compare(l.Added)
				}
				return 0
			})
		}
		if settings.SortDown {
			slices.Reverse(list)
		}
	}
}

func (a *App) setSort(order string) {
	s := a.lib.Settings()
	s.Sort = order
	a.lib.SetSettings(s)
	a.changed()
}

// results are the tracks matching the search field.
func (a *App) results() []int {
	q := strings.ToLower(strings.TrimSpace(a.query))
	if q == a.searchQ {
		return a.found
	}
	a.searchQ, a.found = q, a.found[:0]
	if q == "" {
		return a.found
	}
	words := strings.Fields(q)
	for _, id := range a.lists.all {
		t, _ := a.track(id)
		text := strings.ToLower(t.Title + " " + t.Artist + " " + t.Album)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			a.found = append(a.found, id)
		}
	}
	return a.found
}

func (a *App) say(message string) {
	a.message, a.messaged = message, time.Now()
}

func (a *App) save() {
	a.run(func() {
		if err := a.lib.Save(); err != nil {
			log.Printf("saving the library: %v", err)
			a.update(func() { a.say("Your library could not be saved: " + err.Error()) })
		}
	})
}

// playList plays ids, starting with the one at index start.
func (a *App) playList(ids []int, start int) {
	if len(ids) == 0 {
		return
	}
	a.newQueue(ids, start)
	a.playIndex(a.index)
}

// A second press on a song this soon after it started is the rest of a double
// click: one wish to play it, not to play and then pause.
const repeatPress = 500 * time.Millisecond

// playFrom plays a track within the list it was chosen in. Pressing the row of
// the song that is loaded pauses or resumes it.
func (a *App) playFrom(ids []int, id int) {
	t, ok := a.track(id)
	if ok && a.isCurrent(t) && a.loading != 0 {
		return // on its way
	}
	if ok && a.isCurrent(t) && a.player.Loaded() {
		if time.Since(a.started) > repeatPress {
			a.toggle()
		}
		return
	}
	a.playList(ids, max(0, slices.Index(ids, id)))
}

// playCard is playFrom for the large cards, whose button says Play: it starts
// or resumes, and never pauses.
func (a *App) playCard(ids []int, id int) {
	if t, ok := a.track(id); ok && a.isCurrent(t) && a.player.Loaded() {
		if !a.player.Playing() {
			a.toggle()
		}
		return
	}
	a.playFrom(ids, id)
}

func (a *App) shuffled(ids []int) []int {
	out := slices.Clone(ids)
	seed := uint64(time.Now().UnixNano())
	for i := len(out) - 1; i > 0; i-- {
		seed = seed*6364136223846793005 + 1442695040888963407
		j := int((seed >> 33) % uint64(i+1))
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (a *App) playIndex(i int) { a.playAt(i, 0) }

// playAt plays the queue's song i from a number of seconds in.
func (a *App) playAt(i int, from float64) { a.start(i, from, 0) }

// start plays the queue's song i; with a fade, the song now playing dies away
// under it.
func (a *App) start(i int, from float64, fade time.Duration) {
	if i < 0 || i >= len(a.queue) {
		return
	}
	a.index = i
	t, ok := a.track(a.queue[i])
	if !ok {
		return
	}
	a.cancelLoad()
	a.saved = rescued{}
	a.current, a.resume = t.ID, from
	source, ready := a.source(t)
	if !ready {
		a.player.Stop()
		a.fetchStream(t, from)
		return
	}
	a.begin(t, source, from, fade)
}

// begin sends the current song's audio to the player.
func (a *App) begin(t library.Track, source string, from float64, fade time.Duration) {
	a.resume = 0
	var err error
	if fade > 0 {
		err = a.player.Fade(source, fade)
	} else {
		err = a.player.Play(source, time.Duration(from*float64(time.Second)), false)
	}
	if err != nil {
		log.Printf("playing %s: %v", t.Path, err)
		a.say("Could not play “" + t.Title + "”: " + err.Error())
		return
	}
	// A kept copy played counts as lately played.
	if a.kept != nil && t.Video != "" && filepath.Dir(source) == a.kept.Dir() {
		a.kept.Get(t.Video)
	}
	a.playingFrom, a.playingSource = a.comesFrom(t, source), source
	a.loadLyrics(t)
	a.warmAhead()
	a.started = time.Now()
	// Carrying on with a song is not another play of it.
	if from == 0 && !a.review.preview.on {
		// A private session leaves no trace of the play, not even the song in
		// the library.
		if !a.unheard() {
			t.ID = a.keep(t.ID)
			now := time.Now()
			a.lib.RecordPlay(t.ID, now)
			a.notePlay(t.ID, now)
		}
		a.announce(t)
	}
	t = a.learnLength(t, source)
	a.remember()
	a.save()
	a.keepGoing(t)
	a.checkAI(t)
}

// loadLyrics looks beside the file, then, in the background, inside it.
func (a *App) loadLyrics(t library.Track) {
	if a.lyricsNow.id == t.ID {
		return
	}
	a.lyricsNow.id, a.lyricsNow.line, a.lyricsNow.loading = t.ID, -1, false
	a.lyricsNow.lyrics = lyrics.Lyrics{}
	a.lyricScroll = &ui.ScrollState{}
	a.askedFor = 0
	file := t.Path
	if t.Video != "" {
		file = t.File
	}
	if file == "" {
		return // only online; looked up when the lyrics are on screen
	}
	if found, ok := lyrics.Beside(file); ok {
		a.lyricsNow.lyrics = found
		return
	}
	if a.ffprobe == "" {
		return
	}
	a.lyricsNow.loading = true
	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		found, _ := lyrics.Embedded(ctx, a.ffprobe, file)
		a.update(func() {
			// Another song may have started meanwhile.
			if a.lyricsNow.id == t.ID {
				a.lyricsNow.lyrics, a.lyricsNow.loading = found, false
			}
		})
	})
}

func (a *App) toggle() {
	switch {
	case a.loading != 0:
		a.cancelLoad()
	case a.player.Loaded():
		a.player.SetPaused(a.player.Playing())
	case a.current != 0:
		a.playAt(a.index, a.resume)
	case len(a.lists.all) > 0:
		a.playList(a.lists.all, 0)
	}
}

// next moves on; auto is true when the song ended by itself.
func (a *App) next(auto bool) {
	if len(a.queue) == 0 {
		return
	}
	a.fx.turn = 1
	switch {
	case auto && a.repeat == repeatOne:
		a.playIndex(a.index)
	case a.following(a.index+1) < len(a.queue):
		a.playIndex(a.following(a.index + 1))
	case a.repeat == repeatAll && a.following(0) < len(a.queue):
		a.playIndex(a.following(0))
	default:
		// The end. Asked for by hand, more is looked for even after the
		// queue was cleared.
		if !auto {
			a.quiet = false
		} else {
			a.player.Stop()
		}
		a.carryOn()
	}
}

func (a *App) previous() {
	a.fx.turn = -1
	switch {
	case a.index > 0:
		a.playIndex(a.index - 1)
	case a.repeat == repeatAll:
		a.playIndex(len(a.queue) - 1)
	default:
		a.playIndex(a.index)
	}
}

func (a *App) seekTo(seconds float64) {
	t, ok := a.track(a.current)
	if !ok {
		return
	}
	seconds = max(0, seconds)
	if t.Seconds > 0 {
		seconds = min(seconds, max(0, t.Seconds-0.2))
	}
	if !a.player.Loaded() {
		a.resume = seconds
		return
	}
	source, ready := a.source(t)
	if !ready {
		// The stream's address has run out; ask for another.
		a.player.Stop()
		a.fetchStream(t, seconds)
		return
	}
	paused := a.player.Loaded() && !a.player.Playing()
	if err := a.player.Play(source, time.Duration(seconds*float64(time.Second)), paused); err != nil {
		a.say(err.Error())
	}
}

func (a *App) setVolume(v float64) {
	a.volume = max(0, min(1, v))
	a.muted = false
	a.player.SetVolume(a.volume)
	s := a.lib.Settings()
	s.Volume = a.volume
	a.lib.SetSettings(s)
}

func (a *App) toggleMute() {
	a.muted = !a.muted
	if a.muted {
		a.player.SetVolume(0)
	} else {
		a.player.SetVolume(a.volume)
	}
}

func (a *App) like(id int) {
	id = a.keep(id)
	a.lib.ToggleLike(id)
	a.refresh()
	a.save()
	if t, ok := a.track(id); ok {
		// A song cannot be both.
		if t.Liked && a.disliked(t) {
			a.setDisliked(t, false)
		}
		// Liking is celebrated; taking it back is not.
		if a.fx.liked == nil {
			a.fx.liked = map[int]time.Time{}
		}
		delete(a.fx.liked, id)
		if t.Liked {
			a.fx.liked[id] = time.Now()
		}
		a.syncLike(t.Video, t.Liked)
	}
}

// open shows one album or artist in the library.
func (a *App) open(kind string, g group) {
	a.page, a.filter, a.kind = pageLibrary, &g, kind
	a.scrollFor(pageLibrary).Y = 0
}

func (a *App) openGroupOf(kind, name, detail string) {
	groups := a.lists.albums
	if kind == "Artist" {
		groups = a.lists.artists
		detail = ""
	}
	for _, g := range groups {
		// Any of an album's singers leads to it.
		byDetail := detail == "" || slices.ContainsFunc(g.ids, func(id int) bool {
			t, ok := a.track(id)
			return ok && strings.EqualFold(t.Artist, detail)
		})
		if strings.EqualFold(g.name, name) && byDetail {
			a.now.closing = a.now.open
			a.open(kind, g)
			return
		}
	}
}

func (a *App) navigate(p page) {
	switch p {
	case pageHome, pageSearch, pageLibrary, pageSettings:
		a.cameFrom = p
	}
	a.page = p
	a.filter, a.pages = nil, nil
	if a.now.open {
		a.now.closing = true
	}
}

// addFolder asks for a music folder, then scans it.
func (a *App) addFolder() {
	win := a.win
	a.run(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "Add a music folder", Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() {
			a.lib.AddFolder(paths[0])
			a.save()
			a.watchFolders()
			a.scanFolders(false)
		})
	})
}

// rescan reads new and changed files in the background, because the user
// asked.
func (a *App) rescan() {
	if a.scan != nil {
		a.say("A scan is already running")
		return
	}
	a.scanFolders(false)
}

// scanFolders scans now, or again after the scan that is running. quiet is
// for scans the user did not ask for.
func (a *App) scanFolders(quiet bool) {
	if a.scan != nil {
		a.again = true
		return
	}
	if len(a.lib.Folders()) == 0 {
		return
	}
	if a.ffprobe == "" {
		a.say("ffprobe was not found, so music cannot be read")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.scan, a.scanning = cancel, "Looking for music…"
	a.run(func() {
		last := time.Time{}
		result, err := a.lib.Scan(ctx, a.ffprobe, func(done, total int) {
			// A few updates a second are enough; thousands would stall the UI.
			if time.Since(last) > 200*time.Millisecond || done == total {
				last = time.Now()
				a.update(func() { a.scanning = "Reading " + strconv.Itoa(done) + " of " + strconv.Itoa(total) })
			}
		})
		cancel()
		a.update(func() {
			a.scan, a.scanning = nil, ""
			a.refresh()
			switch {
			case err != nil && ctx.Err() == nil:
				a.say("The scan stopped: " + err.Error())
			case result.Added > 0 || result.Removed > 0 || result.Failed > 0 && !quiet:
				a.say(strconv.Itoa(result.Added) + " added, " + strconv.Itoa(result.Removed) + " removed, " + strconv.Itoa(result.Failed) + " unreadable")
			}
			if a.again {
				a.again = false
				a.scanFolders(true)
			}
		})
	})
}

// tick runs a few times a second while the window is open.
func (a *App) tick() bool {
	changed := false
	// A song tried from the check list ends with the list.
	if a.review.preview.on && (a.page != pageImport || !a.review.open) {
		a.endPreview()
		changed = true
	}
	if done, err := a.player.Ended(); done {
		t, _ := a.track(a.current)
		online := t.Video != "" && t.File == ""
		// ffmpeg grumbles at the end of some good files; only a stream that
		// stopped well short of its end was cut off.
		if errors.Is(err, audio.ErrCut) && (!online || a.position() > t.Seconds-10) {
			err = nil
		}
		if err != nil {
			log.Printf("playing %s: %v", t.Video, err)
			if online && a.web() && a.rescue(t, a.position()) {
				return true
			}
			a.player.Stop()
			a.skipPast(t, err)
		} else if a.sleepAfterSong {
			a.sleepAfterSong = false
			a.player.Stop()
			a.resume = 0
			a.say("Sleep timer: stopped")
		} else {
			a.next(true)
		}
		changed = true
	}
	now := time.Now()
	if a.player.Playing() && a.player.Position() > 3*time.Second {
		a.failures = 0
	}
	if a.undo != nil && !a.canUndo() {
		a.undo, changed = nil, true
	}
	if gap := now.Sub(a.ticked); gap < 2*time.Second && a.player.Playing() && !a.unheard() {
		a.lib.AddListened(a.current, gap.Seconds())
	}
	a.ticked = now
	a.backUpDaily(now)
	a.prefetch()
	a.askNextAI()
	a.preloadNext()
	a.scrobble()
	a.syncDiscord()
	a.keepPlaying()
	a.saveHome()
	changed = a.checkSleep() || changed
	changed = a.checkCrossfade() || changed
	if a.message != "" && time.Since(a.messaged) > 4*time.Second {
		a.message, changed = "", true
	}
	// Written now and then, so that a crash or power cut loses little.
	if a.player.Playing() && time.Since(a.remembered) > 10*time.Second {
		a.remember()
		a.save()
	}
	return changed || a.player.Playing() || a.loading != 0 || len(a.downloading) > 0
}

// shutdown stops the sound and the background work and saves.
func (a *App) shutdown() {
	a.cancelSignIn() // closes the browser and deletes its profile
	a.remember()
	a.player.Stop()
	for _, stop := range a.watchers {
		stop()
	}
	if a.scan != nil {
		a.scan()
	}
	if err := a.lib.Save(); err != nil {
		log.Printf("saving the library on exit: %v", err)
	}
}
