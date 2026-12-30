package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"

	"museflow/internal/imports"
	"museflow/internal/library"
	"museflow/internal/ytm"
)

// Fetching from elsewhere: a connected YouTube Music account, a
// link, a Spotify data download or a phone backup. Everything is gathered in
// the background and then added to the library in one step.

type importState struct {
	busy         bool
	label        string
	done, total  int
	stop         context.CancelFunc
	ticket       int
	result, note string
	problem      string

	link string
	// embed is where a public Spotify list is read; tests change it.
	embed  string
	client *http.Client
	copy   func(text string)
}

// progress tells the window how far a fetch has got.
type progress func(label string, done, total int)

// fetchInto runs work in the background. work returns the step that adds what
// it found, which runs on the UI thread and says what was added.
func (a *App) fetchInto(label string, quiet bool, work func(ctx context.Context, report progress) (func() string, error)) bool {
	m := &a.imports
	if m.busy {
		if !quiet {
			a.say("Something is already being fetched")
		}
		return false
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Hour)
	m.ticket++
	ticket := m.ticket
	m.busy, m.label, m.done, m.total, m.stop = true, label, 0, 0, stop
	m.result, m.note, m.problem = "", "", ""
	a.spawn(func() {
		defer stop()
		last := time.Time{}
		apply, err := work(ctx, func(label string, done, total int) {
			if time.Since(last) < 200*time.Millisecond && done != total {
				return
			}
			last = time.Now()
			a.update(func() {
				if m.ticket == ticket {
					m.label, m.done, m.total = label, done, total
				}
			})
		})
		a.update(func() {
			if m.ticket != ticket {
				return // stopped
			}
			m.busy, m.stop = false, nil
			if err != nil {
				log.Printf("fetching: %v", err)
				m.problem = err.Error()
				if !quiet {
					a.say(err.Error())
				}
				return
			}
			m.result = apply()
			a.changed()
			if !quiet && m.result != "" {
				a.say(m.result)
			}
		})
	})
	return true
}

func (a *App) stopImport() {
	m := &a.imports
	if m.stop != nil {
		m.stop()
	}
	m.ticket++
	m.busy, m.stop = false, nil
}

// addSongs puts online songs into the library, those already there left as
// they are, and returns their ids in the same order.
func (a *App) addSongs(items []ytm.Item) []int {
	var fresh []library.Track
	seen := map[string]bool{}
	now := time.Now()
	for _, item := range items {
		if item.VideoID == "" || seen[item.VideoID] {
			continue
		}
		seen[item.VideoID] = true
		if _, ok := a.videoIDs[item.VideoID]; ok {
			continue
		}
		artist := item.Artist
		if artist == "" {
			artist = "Unknown artist"
		}
		fresh = append(fresh, library.Track{Path: "ytm:" + item.VideoID, Video: item.VideoID, Title: item.Title, Artist: artist,
			Album: item.Album, Seconds: item.Seconds, Art: item.Thumbnail, ArtistID: item.ArtistID, AlbumID: item.AlbumID, Artists: creditsOf(item), Added: now})
	}
	if len(fresh) > 0 {
		a.lib.Put(fresh...)
		a.refresh()
	}
	ids := make([]int, 0, len(items))
	for _, item := range items {
		if id, ok := a.videoIDs[item.VideoID]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

// summary joins what was added into one sentence.
func added(liked, lists, artists, albums int) string {
	var parts []string
	for _, p := range []struct {
		n         int
		one, many string
	}{{liked, "liked song", "liked songs"}, {lists, "playlist", "playlists"}, {artists, "artist", "artists"}, {albums, "album", "albums"}} {
		if p.n > 0 {
			parts = append(parts, count(p.n, p.one, p.many))
		}
	}
	if len(parts) == 0 {
		return "Already up to date"
	}
	return "Fetched " + strings.Join(parts, ", ")
}

// ----- YouTube Music account -----

type remoteList struct {
	item  ytm.Item
	songs []ytm.Item
}

// syncYTM brings the signed-in library into this one: liked songs, playlists,
// followed artists, saved albums and, the first time, what was played lately.
func (a *App) syncYTM(quiet bool) {
	if !a.account.signed || !a.web() {
		return
	}
	first := a.lib.Settings().SyncedYTM.IsZero()
	a.fetchInto("Fetching your YouTube Music library", quiet, func(ctx context.Context, report progress) (func() string, error) {
		report("Liked songs", 0, 0)
		liked, err := a.yt.Library(ctx, ytm.LikedSongs)
		if err != nil {
			return nil, err
		}
		playlists, err := a.yt.Library(ctx, ytm.SavedPlaylists)
		if err != nil {
			return nil, err
		}
		var lists []remoteList
		for i, p := range playlists {
			// The liked list is fetched above; saved episodes are not songs.
			if id := ytm.PlaylistID(p.BrowseID); p.Kind != ytm.Playlist || id == "LM" || id == "SE" {
				continue
			}
			report("Playlists", i+1, len(playlists))
			page, err := a.yt.Open(ctx, p.BrowseID)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err != nil {
				log.Printf("playlist %s: %v", p.BrowseID, err)
				continue // an empty one, or one that was taken down
			}
			lists = append(lists, remoteList{p, page.Songs()})
		}
		report("Artists and albums", 0, 0)
		// These parts are welcome but not essential.
		artists, err := a.yt.Library(ctx, ytm.FollowedArtists)
		if err != nil {
			log.Printf("followed artists: %v", err)
		}
		albums, err := a.yt.Library(ctx, ytm.SavedAlbums)
		if err != nil {
			log.Printf("saved albums: %v", err)
		}
		var history []ytm.Item
		if first {
			if history, err = a.yt.Library(ctx, ytm.History); err != nil {
				log.Printf("history: %v", err)
			}
		}
		return func() string {
			songsLiked := a.lib.Like(a.addSongs(liked)...)
			kept := 0
			for _, list := range lists {
				if a.lib.ImportPlaylist(list.item.Title, "ytm:"+list.item.BrowseID, a.addSongs(list.songs)) != 0 {
					kept++
				}
			}
			followed := a.lib.Follow(artistsOf(artists)...)
			saved := a.lib.SaveAlbums(albumsOf(albums)...)
			// The account gives no times, so these show as recent without
			// counting as listening.
			a.lib.Recall(a.addSongs(history), time.Now())
			s := a.lib.Settings()
			s.SyncedYTM = time.Now()
			a.lib.SetSettings(s)
			return added(songsLiked, kept, followed, saved)
		}, nil
	})
}

func artistsOf(items []ytm.Item) []library.Artist {
	var out []library.Artist
	for _, item := range items {
		if item.Kind == ytm.Artist {
			out = append(out, library.Artist{ID: item.BrowseID, Name: item.Title, Image: item.Thumbnail})
		}
	}
	return out
}

func albumsOf(items []ytm.Item) []library.Album {
	var out []library.Album
	now := time.Now()
	for i, item := range items {
		if item.Kind == ytm.Album {
			// Kept in the order the account lists them.
			out = append(out, library.Album{ID: item.BrowseID, Title: item.Title, Artist: item.Artist, Image: item.Thumbnail,
				Added: now.Add(-time.Duration(i) * time.Second)})
		}
	}
	return out
}

// ----- finding songs -----

type matchedList struct {
	list  imports.List
	songs []ytm.Item
	// unsure are the songs to be checked by the listener, and unasked counts
	// those whose search failed.
	unsure  []reviewItem
	unasked int
}

// match finds the lists' songs on YouTube Music.
func (a *App) match(ctx context.Context, report progress, lists []imports.List) (out []matchedList, missing int, err error) {
	search := imports.Songs(a.yt.Search)
	total, before := 0, 0
	for _, l := range lists {
		total += len(l.Tracks)
	}
	for _, l := range lists {
		m := matchedList{list: l}
		// What was chosen or skipped before is not searched for again.
		var ask []imports.Track
		var places []int
		known := make([]ytm.Item, len(l.Tracks))
		skipped := make([]bool, len(l.Tracks))
		for i, t := range l.Tracks {
			if t.VideoID == "" {
				known[i], skipped[i] = a.review.decided(t)
			}
			if known[i].VideoID == "" && !skipped[i] {
				ask, places = append(ask, t), append(places, i)
			}
		}
		had := before + len(l.Tracks) - len(ask)
		found, err := imports.Find(ctx, search, ask, func(done int) { report("Finding your songs", had+done, total) })
		if err != nil {
			return out, missing, err
		}
		before += len(l.Tracks)
		near := map[int][]ytm.Item{}
		for j, f := range found {
			known[places[j]], near[places[j]] = f.Item, f.Near
			if f.Unasked {
				// Not "not found": nothing was learnt, so it is not listed
				// where it could be skipped for good.
				skipped[places[j]] = true
				m.unasked++
			}
		}
		for i, item := range known {
			switch {
			case skipped[i]:
			case item.VideoID != "":
				m.songs = append(m.songs, item)
			case l.Source != "":
				m.unsure = append(m.unsure, reviewItem{Want: l.Tracks[i], List: l.Name, Source: l.Source, Liked: l.Liked, Near: near[i]})
			default:
				missing++
			}
		}
		out = append(out, m)
	}
	return out, missing, nil
}

// keepLists adds matched lists: the liked one as likes, the rest as
// playlists.
func (a *App) keepLists(lists []matchedList) (liked, playlists int) {
	for _, l := range lists {
		ids := a.addSongs(l.songs)
		if len(ids) == 0 {
			continue
		}
		if l.list.Liked {
			liked += a.lib.Like(ids...)
		} else if a.lib.ImportPlaylist(l.list.Name, l.list.Source, ids) != 0 {
			playlists++
		}
	}
	return liked, playlists
}

func notFound(missing int) string {
	if missing == 0 {
		return ""
	}
	return count(missing, "song was", "songs were") + " not found on YouTube Music"
}

// notAsked adds, to what an import says, the songs whose search failed.
func notAsked(said string, lists []matchedList) string {
	n := 0
	for _, l := range lists {
		n += l.unasked
	}
	if n == 0 {
		return said
	}
	return said + ". " + count(n, "song", "songs") + " could not be searched for; import again to get " + map[bool]string{true: "it", false: "them"}[n == 1]
}

// checkLater adds, to what an import says, the songs waiting to be checked.
func checkLater(said string, n int) string {
	if n == 0 {
		return said
	}
	return said + ". " + count(n, "song", "songs") + " to check, under Bring your music"
}

// leftOut is said after an import, naming the songs that did not come with it:
// the page that opens shows only those that did.
func leftOut(said string, missing int) string {
	if missing == 0 {
		return said
	}
	return said + ". " + notFound(missing)
}

// sameName compares two names as two catalogues would write them.
func sameName(x, y string) bool {
	plain := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	return plain(x) != "" && plain(x) == plain(y)
}

// How often a connected account is read again by itself.
const syncEvery = 24 * time.Hour

// autoSync brings connected accounts up to date when they are due.
func (a *App) autoSync() {
	s := a.lib.Settings()
	if s.NoAccountSync || !a.web() || a.imports.busy {
		return
	}
	switch {
	case a.account.signed && time.Since(s.SyncedYTM) > syncEvery:
		a.syncYTM(true)
	}
}

// ----- links, files and the phone -----

// importLink fetches what a pasted address points at.
func (a *App) importLink() {
	input := strings.TrimSpace(a.imports.link)
	// A share code holds its songs, so it needs no internet.
	if imports.HasShareCode(input) {
		a.addShared(input)
		return
	}
	if tracks := imports.SpotifyTracks(input); len(tracks) > 1 {
		a.importTracks(tracks)
		return
	}
	kind, id := imports.FindLink(input)
	if kind == imports.Unknown {
		a.say("Paste a MuseFlow share code, or a YouTube Music, YouTube or Spotify link")
		return
	}
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	if kind == imports.YouTubeSong {
		a.imports.link = ""
		a.playSong(ytm.Item{Kind: ytm.Song, VideoID: id, Title: "Linked song"})
		return
	}
	embed, client := a.imports.embed, a.imports.client
	if embed == "" {
		embed = imports.SpotifyEmbed
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	a.fetchInto("Reading the link", false, func(ctx context.Context, report progress) (func() string, error) {
		var list imports.List
		var songs []ytm.Item
		var matched []matchedList
		missing := 0
		switch kind {
		case imports.YouTubeMix:
			got, err := a.yt.Radio(ctx, id)
			if err != nil || len(got) == 0 {
				return nil, errors.New("that mix could not be read")
			}
			list, songs = imports.List{Name: "Mix: " + got[0].Title, Source: "ytm:mix:" + id}, got
		case imports.YouTubePlaylist, imports.YouTubeAlbum:
			page := id
			if kind == imports.YouTubePlaylist {
				page = "VL" + id
			}
			got, err := a.yt.Open(ctx, page)
			if err != nil {
				return nil, errors.New("that playlist could not be read; it may be private")
			}
			list = imports.List{Name: got.Title, Source: "ytm:" + page}
			songs = got.Songs()
			if list.Name == "" {
				list.Name = "Imported playlist"
			}
		default:
			got, err := imports.PublicSpotify(ctx, client, embed, kind, id)
			if err != nil {
				return nil, err
			}
			var lost int
			matched, lost, err = a.match(ctx, report, []imports.List{got})
			if err != nil {
				return nil, err
			}
			list, songs, missing = got, matched[0].songs, lost
		}
		if len(songs) == 0 && toCheck(matched) == 0 {
			return nil, errors.New("none of its songs could be found")
		}
		return func() string {
			a.keepUnsure(matched)
			a.imports.link = ""
			a.imports.note = strings.TrimSpace(list.Note + " " + notFound(missing))
			if len(songs) == 0 {
				return notAsked(checkLater("Nothing was certain enough to add", toCheck(matched)), matched)
			}
			playlist := a.lib.ImportPlaylist(list.Name, list.Source, a.addSongs(songs))
			a.changed()
			a.openPlaylist(playlist)
			return notAsked(checkLater(leftOut("Imported “"+list.Name+"”, "+count(len(songs), "song", "songs"), missing), toCheck(matched)), matched)
		}, nil
	})
}

// importSpotifyFile reads Spotify's data download.
func (a *App) importSpotifyFile(path string) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	a.fetchInto("Reading your Spotify data", false, func(ctx context.Context, report progress) (func() string, error) {
		lists, err := imports.Export(path)
		if err != nil {
			return nil, err
		}
		matched, missing, err := a.match(ctx, report, lists)
		if err != nil {
			return nil, err
		}
		return func() string {
			a.keepUnsure(matched)
			liked, playlists := a.keepLists(matched)
			a.imports.note = notFound(missing)
			return notAsked(checkLater(added(liked, playlists, 0, 0), toCheck(matched)), matched)
		}, nil
	})
}

// restorePhone adds what a phone backup holds. Nothing here is replaced, and
// the phone's settings are not read.
func (a *App) restorePhone(backup imports.PhoneBackup) {
	// Songs that were files on the phone are matched to files on this PC.
	local := map[string]int{}
	for _, t := range a.tracks {
		if t.Video == "" {
			local[strings.ToLower(t.Title)+"\x00"+strings.ToLower(t.Artist)] = t.ID
		}
	}
	var online []ytm.Item
	for _, s := range backup.Songs {
		if s.VideoID != "" {
			online = append(online, ytm.Item{Kind: ytm.Song, VideoID: s.VideoID, Title: s.Title, Artist: s.Artist, Album: s.Album,
				Seconds: s.Seconds, Thumbnail: s.Image, ArtistID: s.ArtistID, AlbumID: s.AlbumID})
		}
	}
	a.addSongs(online)
	ids := make([]int, len(backup.Songs))
	missing := 0
	var liked []int
	for i, s := range backup.Songs {
		if s.VideoID != "" {
			ids[i] = a.videoIDs[s.VideoID]
		} else {
			ids[i] = local[strings.ToLower(s.Title)+"\x00"+strings.ToLower(s.Artist)]
		}
		switch {
		case ids[i] == 0:
			missing++
		case s.Liked:
			liked = append(liked, ids[i])
		}
	}
	likes := a.lib.Like(liked...)
	lists := 0
	for _, p := range backup.Playlists {
		var songs []int
		for _, i := range p.Songs {
			if ids[i] != 0 {
				songs = append(songs, ids[i])
			}
		}
		if a.lib.ImportPlaylist(p.Name, p.Source, songs) != 0 {
			lists++
		}
	}
	var artists []library.Artist
	for _, ar := range backup.Artists {
		artists = append(artists, library.Artist{ID: ar.ID, Name: ar.Name, Image: ar.Image, Added: ar.Added})
	}
	var albums []library.Album
	for _, al := range backup.Albums {
		albums = append(albums, library.Album{ID: al.ID, Title: al.Title, Artist: al.Artist, Image: al.Image, Added: al.Added})
	}
	followed, saved := a.lib.Follow(artists...), a.lib.SaveAlbums(albums...)
	var plays []library.Heard
	for _, p := range backup.Plays {
		if ids[p.Song] != 0 {
			plays = append(plays, library.Heard{Track: ids[p.Song], At: p.At, Seconds: p.Seconds})
		}
	}
	heard := a.lib.AddHistory(plays)
	a.changed()
	a.imports.result = added(likes, lists, followed, saved)
	if heard > 0 {
		a.imports.result += " and " + count(heard, "play", "plays") + " of history"
	}
	a.imports.note = "The phone's settings were left out."
	if missing > 0 {
		a.imports.note += " " + count(missing, "song was", "songs were") + " only files on the phone and could not be brought over."
	}
	a.say("Phone backup restored")
}
