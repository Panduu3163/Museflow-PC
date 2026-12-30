package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Service is LRCLIB, a free lyrics database that needs no account.
const Service = "https://lrclib.net"

type record struct {
	Title    string  `json:"trackName"`
	Artist   string  `json:"artistName"`
	Duration float64 `json:"duration"`
	Synced   string  `json:"syncedLyrics"`
	Plain    string  `json:"plainLyrics"`
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// mainTitle drops what catalogues add in brackets: "(feat. …)", "[Remaster]".
func mainTitle(s string) string {
	if i := strings.IndexAny(s, "(["); i > 0 {
		s = s[:i]
	}
	if before, _, ok := strings.Cut(s, " - "); ok {
		s = before
	}
	// Videos add the series after a bar: "Arz Kiya Hai | Coke Studio".
	s, _, _ = strings.Cut(s, "||")
	if before, _, ok := strings.Cut(s, " | "); ok {
		s = before
	}
	return strings.TrimSpace(s)
}

// matches says whether a record is of this recording. Words of another song
// are worse than none.
func (r record) matches(title, artist string, seconds float64) bool {
	got, want := letters(mainTitle(r.Title)), letters(mainTitle(title))
	a, b := letters(r.Artist), letters(artist)
	if got == "" || got != want || a == "" || b == "" || !strings.Contains(a, b) && !strings.Contains(b, a) {
		return false
	}
	// A record of another version is believed only when it is as long.
	if !slices.Equal(versions(r.Title), versions(title)) && (seconds <= 0 || math.Abs(r.Duration-seconds) > 2) {
		return false
	}
	return seconds <= 0 || math.Abs(r.Duration-seconds) <= 4
}

func (r record) words() (Lyrics, bool) {
	text := r.Synced
	if strings.TrimSpace(text) == "" {
		text = r.Plain
	}
	l := Parse(text)
	return l, len(l.Lines) > 0
}

func fetch(ctx context.Context, client *http.Client, address string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	// LRCLIB asks clients to say what they are.
	req.Header.Set("User-Agent", "MuseFlow-PC")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New("the lyrics service answered HTTP " + strconv.Itoa(resp.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// Online asks the service at base for a recording's words. It returns no
// lines, and no error, when there are none.
func Online(ctx context.Context, client *http.Client, base, title, artist string, seconds float64) (Lyrics, error) {
	// Only the first artist: services list collaborators in their own ways.
	first, _, _ := strings.Cut(artist, ",")
	first, _, _ = strings.Cut(first, " & ")
	first = strings.TrimSpace(first)
	if strings.TrimSpace(title) == "" || first == "" || first == "Unknown artist" {
		return Lyrics{}, nil
	}
	query := url.Values{"track_name": {mainTitle(title)}, "artist_name": {first}}
	exact := url.Values{"track_name": {mainTitle(title)}, "artist_name": {first}}
	if seconds >= 1 && seconds <= 3600 {
		exact.Set("duration", strconv.Itoa(int(math.Round(seconds))))
	}
	var one record
	if err := fetch(ctx, client, base+"/api/get?"+exact.Encode(), &one); err != nil {
		return Lyrics{}, err
	}
	if l, ok := one.words(); ok && one.matches(title, first, seconds) {
		return l, nil
	}
	var found []record
	if err := fetch(ctx, client, base+"/api/search?"+query.Encode(), &found); err != nil {
		return Lyrics{}, err
	}
	// Timed words first.
	var plain Lyrics
	for _, r := range found {
		if !r.matches(title, first, seconds) {
			continue
		}
		if l, ok := r.words(); ok {
			if l.Synced {
				return l, nil
			}
			if len(plain.Lines) == 0 {
				plain = l
			}
		}
	}
	return plain, nil
}
