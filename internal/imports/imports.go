// Package imports brings playlists and likes over from elsewhere: a public
// link or Spotify's data download, and finds each song on YouTube Music so that
// it can be played.
package imports

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"museflow/internal/ytm"
)

// Track is a song to be brought over. VideoID is set when it is already known.
type Track struct {
	Title   string
	Artists []string
	Album   string
	Seconds float64
	VideoID string
}

// List is one playlist, or the liked songs.
type List struct {
	Name string
	// Source says where the list came from, so that importing it again
	// renews it rather than making a second one.
	Source string
	Liked  bool
	Tracks []Track
	// Note tells what could not be read.
	Note string
}

// Kind is what a link points at.
type Kind int

// The kinds of link that can be imported.
const (
	Unknown Kind = iota
	SpotifyPlaylist
	SpotifyAlbum
	SpotifyTrack
	YouTubePlaylist
	YouTubeAlbum
	YouTubeSong
	// YouTubeMix is a mix YouTube makes around a song, given as that song.
	YouTubeMix
)

var (
	spotifyLink = regexp.MustCompile(`(?:open\.spotify\.com/(?:intl-[a-z-]+/)?|spotify:)(playlist|album|track)[/:]([A-Za-z0-9]{10,40})`)
	plainID     = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// ParseLink reads a Spotify, YouTube or YouTube Music address.
func ParseLink(input string) (Kind, string) {
	input = strings.TrimSpace(input)
	if m := spotifyLink.FindStringSubmatch(input); m != nil {
		return map[string]Kind{"playlist": SpotifyPlaylist, "album": SpotifyAlbum, "track": SpotifyTrack}[m[1]], m[2]
	}
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	u, err := url.Parse(input)
	if err != nil {
		return Unknown, ""
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(strings.TrimPrefix(host, "www."), "m.")
	switch host {
	case "youtu.be":
		if id := strings.Trim(u.Path, "/"); len(id) == 11 && plainID.MatchString(id) {
			return YouTubeSong, id
		}
	case "youtube.com", "music.youtube.com":
		if id, ok := strings.CutPrefix(u.Path, "/browse/"); ok && plainID.MatchString(id) {
			if strings.HasPrefix(id, "MPRE") {
				return YouTubeAlbum, id
			}
			return YouTubePlaylist, strings.TrimPrefix(id, "VL")
		}
		if id := u.Query().Get("list"); plainID.MatchString(id) {
			// A mix has no page of songs; it is named after the song it
			// starts from. Lists YouTube Music puts together do have one.
			if strings.HasPrefix(id, "RD") && !strings.HasPrefix(id, "RDCLAK") {
				if v := u.Query().Get("v"); len(v) == 11 && plainID.MatchString(v) {
					return YouTubeMix, v
				}
				if len(id) >= 13 {
					return YouTubeMix, id[len(id)-11:]
				}
			}
			return YouTubePlaylist, id
		}
		if id := u.Query().Get("v"); len(id) == 11 && plainID.MatchString(id) {
			return YouTubeSong, id
		}
	}
	return Unknown, ""
}

// FindLink reads the first address in text, as a message holds one among
// other words.
func FindLink(text string) (Kind, string) {
	for _, word := range strings.Fields(text) {
		if kind, id := ParseLink(word); kind != Unknown {
			return kind, id
		}
	}
	return ParseLink(text)
}

// SpotifyTracks are the songs named by the links in text, each once: what
// Spotify copies when several songs are selected.
func SpotifyTracks(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range spotifyLink.FindAllStringSubmatch(text, -1) {
		if m[1] == "track" && !seen[m[2]] {
			seen[m[2]] = true
			out = append(out, m[2])
		}
	}
	return out
}

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json"[^>]*>(.*?)</script>`)

// SpotifyEmbed is the address of the page Spotify offers for showing a list on
// other sites, which needs no account.
const SpotifyEmbed = "https://open.spotify.com/embed/"

// The page for other sites lists no more than this many songs.
const embedLimit = 100

// PublicSpotify reads a public playlist, album or song from that page.
func PublicSpotify(ctx context.Context, client *http.Client, base string, kind Kind, id string) (List, error) {
	name := map[Kind]string{SpotifyPlaylist: "playlist", SpotifyAlbum: "album", SpotifyTrack: "track"}[kind]
	if name == "" {
		return List{}, errors.New("that is not a Spotify link")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+name+"/"+id, nil)
	if err != nil {
		return List{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return List{}, errors.New("Spotify could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return List{}, errors.New("that link could not be read; the playlist may be private")
	}
	page, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return List{}, err
	}
	return parseEmbed(page, name, id)
}

func parseEmbed(page []byte, kind, id string) (List, error) {
	unreadable := errors.New("Spotify's page held no song list; it may have changed, or the list is private")
	m := nextData.FindSubmatch(page)
	if m == nil {
		return List{}, unreadable
	}
	type track struct {
		Title    string  `json:"title"`
		Subtitle string  `json:"subtitle"`
		Duration float64 `json:"duration"` // milliseconds
	}
	var root struct {
		Props struct {
			PageProps struct {
				State struct {
					Data struct {
						Entity struct {
							Title     string  `json:"title"`
							Name      string  `json:"name"`
							Subtitle  string  `json:"subtitle"`
							Duration  float64 `json:"duration"`
							TrackList []track `json:"trackList"`
							// A single song's page names its artists here.
							Artists []struct {
								Name string `json:"name"`
							} `json:"artists"`
						} `json:"entity"`
					} `json:"data"`
				} `json:"state"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if json.Unmarshal(m[1], &root) != nil {
		return List{}, unreadable
	}
	entity := root.Props.PageProps.State.Data.Entity
	out := List{Name: entity.Title, Source: "spotify:" + kind + ":" + id}
	if out.Name == "" {
		out.Name = entity.Name
	}
	tracks := entity.TrackList
	if len(tracks) == 0 && kind == "track" {
		tracks = []track{{Title: out.Name, Subtitle: entity.Subtitle, Duration: entity.Duration}}
	}
	var by []string
	if kind == "track" {
		for _, artist := range entity.Artists {
			by = append(by, artist.Name)
		}
	}
	for _, t := range tracks {
		if strings.TrimSpace(t.Title) == "" {
			continue
		}
		artists := by
		if len(artists) == 0 {
			names := t.Subtitle
			if names == "" {
				names = entity.Subtitle
			}
			artists = splitArtists(names)
		}
		album := ""
		if kind == "album" {
			album = out.Name
		}
		out.Tracks = append(out.Tracks, Track{Title: t.Title, Artists: artists, Album: album, Seconds: t.Duration / 1000})
	}
	if len(out.Tracks) == 0 {
		return List{}, unreadable
	}
	if kind != "track" && len(out.Tracks) >= embedLimit {
		out.Note = "Spotify shows only the first 100 songs of a public list; use your data download for the rest."
	}
	return out, nil
}

func splitArtists(s string) []string {
	var out []string
	for _, name := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '&' }) {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

var extras = regexp.MustCompile(`(?i)[(\[][^)\]]*(feat|ft\.|with |official|audio|video|lyric|remaster)[^)\]]*[)\]]`)

// fromFilm is what YouTube Music adds to a film's songs, as in "Kesariya (From
// "Brahmastra")". Only a bracket that starts so: "(Away From Home)" is part of
// a name.
var fromFilm = regexp.MustCompile(`(?i)[(\[]\s*from\s[^)\]]*[)\]]`)

// filmEnding is how Spotify names a film's song instead: Title - From "Film",
// with straight or curly quotes, or Title - Original Motion Picture Soundtrack.
// The film must be quoted, so that "Love - From The Start" stays whole.
var filmEnding = regexp.MustCompile(`(?i)\s+[-–—]\s+(?:from\s+(?:["“][^"“”]*["”]|['‘].*['’])|original motion picture soundtrack)\s*$`)

// songName is a title without the film it is named after.
func songName(title string) string {
	for {
		short := filmEnding.ReplaceAllString(title, "")
		if short == title {
			return title
		}
		title = short
	}
}

// plain reduces a name to what two catalogues would agree on.
func plain(s string) string {
	s = songName(s)
	s = extras.ReplaceAllString(s, "")
	s = fromFilm.ReplaceAllString(s, "")
	if before, after, ok := strings.Cut(s, " - "); ok && strings.Contains(strings.ToLower(after), "remaster") {
		s = before
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Same says whether a search result is the wanted song: the same title, a
// shared artist and about the same length. A wrong song is worse than none.
func Same(found ytm.Item, want Track) bool {
	title := plain(want.Title)
	if found.Kind != ytm.Song || title == "" || plain(found.Title) != title {
		return false
	}
	theirs := plain(found.Artist)
	shared := len(want.Artists) == 0
	for _, artist := range want.Artists {
		if a := plain(artist); a != "" && theirs != "" && (strings.Contains(theirs, a) || strings.Contains(a, theirs)) {
			shared = true
		}
	}
	return shared && (want.Seconds <= 0 || found.Seconds <= 0 || math.Abs(found.Seconds-want.Seconds) <= 7)
}

// Search looks songs up on YouTube Music.
type Search func(ctx context.Context, query string) ([]ytm.Item, error)

// Songs makes a Search from a client's.
func Songs(search func(context.Context, string, ytm.Filter) ([]ytm.Section, error)) Search {
	return func(ctx context.Context, query string) ([]ytm.Item, error) {
		sections, err := search(ctx, query, ytm.Songs)
		var out []ytm.Item
		for _, s := range sections {
			out = append(out, s.Items...)
		}
		return out, err
	}
}

// Searches at once. More would look like something other than a person.
const workers = 3

// Found is what a search says about one wanted song: the song it clearly is,
// with no VideoID when none is, and then the nearest ones to choose from.
type Found struct {
	Item ytm.Item
	Near []ytm.Item
	// Unasked says the search for it failed, so nothing is known about it.
	Unasked bool
}

// Match finds each track on YouTube Music. The result has one item for each
// track, in order, with no VideoID where nothing clearly matched. It stops
// early when ctx ends or the service cannot be reached.
func Match(ctx context.Context, search Search, tracks []Track, progress func(done int)) ([]ytm.Item, error) {
	found, err := Find(ctx, search, tracks, progress)
	out := make([]ytm.Item, len(found))
	for i, f := range found {
		out[i] = f.Item
	}
	return out, err
}

// Find is Match that also keeps the near ones of the songs it is not sure of.
func Find(ctx context.Context, search Search, tracks []Track, progress func(done int)) ([]Found, error) {
	out := make([]Found, len(tracks))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var failure error
	done, failed := 0, 0
	searched, unasked := 0, 0
	var last error
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range jobs {
				t := tracks[i]
				var err error
				if t.VideoID != "" {
					out[i].Item = ytm.Item{Kind: ytm.Song, VideoID: t.VideoID, Title: t.Title, Artist: strings.Join(t.Artists, ", "), Album: t.Album, Seconds: t.Seconds}
				} else {
					var found []ytm.Item
					first := ""
					if len(t.Artists) > 0 {
						first = t.Artists[0]
					}
					found, err = search(ctx, strings.TrimSpace(songName(t.Title)+" "+first))
					for _, item := range found {
						if Same(item, t) {
							out[i].Item = item
							break
						}
					}
					if out[i].Item.VideoID == "" {
						out[i].Near = near(found, t)
					}
				}
				mu.Lock()
				done++
				if t.VideoID == "" {
					searched++
				}
				if err != nil {
					out[i].Unasked = true
					unasked, last = unasked+1, err
				}
				if err != nil && ctx.Err() == nil {
					// Refused, more searches only make it last longer. Several
					// other failures in a row mean the line is down.
					if failed++; failed >= 5 || errors.Is(err, ytm.ErrRefused) {
						if failure == nil {
							failure = err
						}
						cancel()
					}
				} else if err == nil {
					failed = 0
				}
				if progress != nil {
					progress(done)
				}
				mu.Unlock()
			}
		})
	}
	for i := range tracks {
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- i:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
	// A short list may fail every time without reaching five.
	if failure == nil && searched > 0 && unasked == searched {
		failure = last
	}
	if failure != nil {
		return out, failure
	}
	return out, ctx.Err()
}
