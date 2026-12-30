package lyrics

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The words are asked of several free services at once, the ones MuseFlow on
// Android and Echo Music use, so that one that is slow, down or without the
// song does not leave it wordless.

// Query is the song whose words are wanted. Video is its YouTube ID, or empty.
type Query struct {
	Title, Artist, Video string
	Seconds              float64
	// plain asks without the words that say which version it is.
	plain bool
}

// Source is one place to ask. It returns no lines, and no error, when it has
// none for the song.
type Source struct {
	Name string
	Get  func(ctx context.Context, q Query) (Lyrics, error)
	// Exact says its times are of the very video asked about, so that other
	// sources' can be checked against them.
	Exact bool
}

// Hosts are the services' addresses; tests put their own.
type Hosts struct {
	LRCLIB, BetterLyrics, KuGouSongs, KuGouLyrics string
	LyricsPlus, SimpMusic                         []string
}

// Public are the services as they are. LyricsPlus and SimpMusic have mirrors,
// tried in turn.
var Public = Hosts{
	LRCLIB:       Service,
	BetterLyrics: "https://api.betterlyrics.org",
	KuGouSongs:   "https://mobileservice.kugou.com",
	KuGouLyrics:  "https://lyrics.kugou.com",
	LyricsPlus: []string{
		"https://lyricsplus.prjktla.my.id", "https://lyricsplus.atomix.one", "https://lyricsplus.binimum.org",
		"https://lyricsplus.prjktla.workers.dev", "https://lyricsplus-seven.vercel.app", "https://lyrics-plus-backend.vercel.app",
	},
	SimpMusic: []string{"https://api-lyrics.simpmusic.org", "https://vivi-yt-music-server.onrender.com"},
}

// Sources are the services in the order their answers are preferred.
func (h Hosts) Sources(client *http.Client) []Source {
	return []Source{
		{Name: "LyricsPlus", Get: func(ctx context.Context, q Query) (Lyrics, error) { return lyricsPlus(ctx, client, h.LyricsPlus, q) }},
		{Name: "BetterLyrics", Get: func(ctx context.Context, q Query) (Lyrics, error) {
			return betterLyrics(ctx, client, h.BetterLyrics, q)
		}},
		{Name: "LRCLIB", Get: func(ctx context.Context, q Query) (Lyrics, error) {
			return Online(ctx, client, h.LRCLIB, q.Title, q.Artist, q.Seconds)
		}},
		{Name: "KuGou", Get: func(ctx context.Context, q Query) (Lyrics, error) { return kugou(ctx, client, h, q) }},
		{Name: "SimpMusic", Get: func(ctx context.Context, q Query) (Lyrics, error) { return simpMusic(ctx, client, h.SimpMusic, q) }},
	}
}

var (
	// overall bounds the whole search; second is how long a timed answer waits
	// for a source preferred to it.
	overall = 12 * time.Second
	second  = 1500 * time.Millisecond
	longest = 4 * time.Second
)

// Best asks every source at once and returns the words to show, with their
// times put right where that can be told (see choose), and whose they are.
// An error means that no source had words and not one could say so.
func Best(ctx context.Context, q Query, sources []Source) (Lyrics, string, error) {
	ctx, cancel := context.WithTimeout(ctx, overall)
	defer cancel()
	// A remix is asked for as a remix, and as the plain song too: what the
	// plain one says can be moved to fit.
	asked := []Query{q}
	if len(versions(q.Title)) > 0 {
		plain := q
		plain.plain = true
		asked = append(asked, plain)
	}
	type answer struct {
		reply
		err error
	}
	answers := make(chan answer, len(sources)*len(asked))
	waiting := 0 // sources that time the very video, still to answer
	for n, q := range asked {
		for i, source := range sources {
			if source.Exact {
				waiting++
			}
			go func() {
				words, err := source.Get(ctx, q)
				words = q.clean(decoded(words))
				if !fits(words, q.Seconds) {
					words = Lyrics{}
				}
				answers <- answer{reply{n*len(sources) + i, words, source.Name, source.Exact}, err}
			}()
		}
	}
	var got []reply
	var failure error
	var impatient, patient <-chan time.Time
	enough := false
	for range len(sources) * len(asked) {
		// Once there are timed words the rest get a moment, and the one that
		// can settle their times somewhat longer.
		if enough && (waiting == 0 || patient == nil) {
			break
		}
		select {
		case <-ctx.Done():
		case <-impatient:
			enough = true
			impatient = nil
			continue
		case <-patient:
			enough, patient = true, nil
			continue
		case a := <-answers:
			if a.exact {
				waiting--
			}
			if a.err != nil {
				failure = a.err
				continue
			}
			if len(a.words.Lines) > 0 {
				got = append(got, a.reply)
				if a.words.Synced && impatient == nil && patient == nil && !enough {
					impatient, patient = time.After(second), time.After(longest)
				}
			}
			continue
		}
		break
	}
	words, from := choose(got)
	if len(words.Lines) > 0 {
		return words, from, nil
	}
	return Lyrics{}, "", failure
}

// credits are how the lines that name a song's makers begin.
var credits = []string{"lyrics by", "composed by", "produced by", "written by", "composer:", "lyricist:", "作词", "作曲", "编曲", "词：", "曲：", "制作人"}

// clean drops the title and credits some services put before the words, and
// takes a notice that a recording has no words for what it is.
func (q Query) clean(l Lyrics) Lyrics {
	title, artist, _ := q.asked()
	for len(l.Lines) > 0 {
		text := strings.ToLower(l.Lines[0].Text)
		all := letters(text)
		heading := text == "" ||
			slices.ContainsFunc(credits, func(c string) bool { return strings.HasPrefix(text, c) }) ||
			// "Singer - Title" or "Title/Singer".
			strings.ContainsAny(text, "-/–—：") && letters(artist) != "" && strings.Contains(all, letters(artist)) ||
			strings.Contains(text, " - ") && letters(title) != "" && strings.Contains(all, letters(title))
		if !heading {
			break
		}
		l.Lines = l.Lines[1:]
	}
	if len(l.Lines) <= 3 && slices.ContainsFunc(l.Lines, func(line Line) bool { return strings.Contains(line.Text, "纯音乐") }) {
		return Lyrics{}
	}
	if len(l.Lines) == 0 {
		return Lyrics{}
	}
	return l
}

// fits says whether timed words can belong to a song of this length.
func fits(l Lyrics, seconds float64) bool {
	if !l.Synced || seconds <= 0 || len(l.Lines) == 0 {
		return true
	}
	return l.Lines[0].At < seconds && l.Lines[len(l.Lines)-1].At <= seconds+8
}

// asked is the title and first artist as the services are asked, and whether
// there is enough to ask with.
func (q Query) asked() (title, artist string, ok bool) {
	artist, _, _ = strings.Cut(q.Artist, ",")
	artist, _, _ = strings.Cut(artist, " & ")
	artist = strings.TrimSpace(artist)
	title = versionedTitle(q.Title)
	if q.plain {
		title = mainTitle(q.Title)
	}
	return title, artist, title != "" && artist != "" && artist != "Unknown artist"
}

func (q Query) duration() string {
	if q.Seconds < 1 || q.Seconds > 3600 {
		return ""
	}
	return strconv.Itoa(int(math.Round(q.Seconds)))
}

// timed sorts lines by time and drops the empty ones at either end.
func timed(lines []Line) Lyrics {
	slices.SortStableFunc(lines, func(a, b Line) int {
		switch {
		case a.At < b.At:
			return -1
		case a.At > b.At:
			return 1
		}
		return 0
	})
	if !slices.ContainsFunc(lines, func(l Line) bool { return l.Text != "" }) {
		return Lyrics{}
	}
	out := Lyrics{Lines: lines, Synced: true}
	tidy(&out)
	return out
}

func lyricsPlus(ctx context.Context, client *http.Client, mirrors []string, q Query) (Lyrics, error) {
	title, artist, ok := q.asked()
	if !ok {
		return Lyrics{}, nil
	}
	query := url.Values{"title": {title}, "artist": {artist}}
	if d := q.duration(); d != "" {
		query.Set("duration", d)
	}
	var last error
	for _, mirror := range mirrors {
		var reply struct {
			Lyrics []struct {
				Time     float64 `json:"time"`
				Text     string  `json:"text"`
				Syllabus []struct {
					Text     string  `json:"text"`
					Time     float64 `json:"time"`
					Duration float64 `json:"duration"`
				} `json:"syllabus"`
			} `json:"lyrics"`
			Synced string `json:"syncedLyrics"`
			Plain  string `json:"plainLyrics"`
		}
		// A mirror that hangs must not use up the others' turns.
		turn, cancel := context.WithTimeout(ctx, 4*time.Second)
		err := fetch(turn, client, mirror+"/v2/lyrics/get?"+query.Encode(), &reply)
		cancel()
		if err != nil {
			last = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		var lines []Line
		for _, item := range reply.Lyrics {
			text := item.Text
			var words []Word
			if len(item.Syllabus) > 0 {
				var whole strings.Builder
				for _, s := range item.Syllabus {
					whole.WriteString(s.Text)
					// Without their own times they are only text.
					if s.Time > 0 || s.Duration > 0 {
						words = append(words, Word{At: s.Time / 1000, End: (s.Time + s.Duration) / 1000, Text: s.Text})
					}
				}
				text = whole.String()
			}
			if text = strings.TrimSpace(text); text != "" && item.Time >= 0 {
				lines = append(lines, Line{At: item.Time / 1000, Text: text, Words: words})
			}
		}
		if len(lines) > 0 {
			return timed(lines), nil
		}
		if reply.Synced != "" {
			return Parse(reply.Synced), nil
		}
		return Parse(reply.Plain), nil
	}
	return Lyrics{}, last
}

func betterLyrics(ctx context.Context, client *http.Client, base string, q Query) (Lyrics, error) {
	title, artist, ok := q.asked()
	if !ok {
		return Lyrics{}, nil
	}
	query := url.Values{"s": {title}, "a": {artist}}
	if d := q.duration(); d != "" {
		query.Set("d", d)
	}
	if q.Video != "" {
		query.Set("videoId", q.Video)
	}
	var reply struct {
		TTML string `json:"ttml"`
	}
	if err := fetch(ctx, client, base+"/getLyrics?"+query.Encode(), &reply); err != nil || reply.TTML == "" {
		return Lyrics{}, err
	}
	return parseTTML(reply.TTML)
}

// parseTTML reads the timed paragraphs of a TTML document and the timed spans
// in them, leaving out the background voices and translations marked inside.
func parseTTML(document string) (Lyrics, error) {
	decoder := xml.NewDecoder(strings.NewReader(document))
	var lines []Line
	var text strings.Builder
	var words []Word
	var word *Word // the timed span being read
	at, inside, skip := 0.0, false, 0
	// add appends to the line, its spaces made single.
	add := func(s string) {
		if strings.TrimSpace(s) == "" {
			// Space with a line break is the document's layout, not the song's.
			if strings.ContainsAny(s, "\r\n") || s == "" {
				return
			}
			s = " "
		}
		if strings.HasPrefix(s, " ") && (text.Len() == 0 || strings.HasSuffix(text.String(), " ")) {
			s = strings.TrimLeft(s, " ")
		}
		text.WriteString(s)
		if word != nil {
			word.Text += s
		} else if n := len(words); n > 0 && strings.TrimSpace(s) == "" {
			words[n-1].Text += s
		}
	}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Lyrics{}, errors.New("the lyrics could not be read")
		}
		switch t := token.(type) {
		case xml.StartElement:
			attribute := func(name string) (float64, bool) {
				for _, a := range t.Attr {
					if a.Name.Local == name {
						return clockSeconds(a.Value)
					}
				}
				return 0, false
			}
			switch {
			case skip > 0:
				skip++
			case t.Name.Local == "p":
				if begin, ok := attribute("begin"); ok {
					at, inside = begin, true
				} else {
					inside = false
				}
				text.Reset()
				words, word = nil, nil
			case inside && slices.ContainsFunc(t.Attr, func(a xml.Attr) bool {
				return a.Name.Local == "role" && strings.HasPrefix(a.Value, "x-")
			}):
				skip = 1
			case inside && t.Name.Local == "span":
				word = nil
				if begin, ok := attribute("begin"); ok {
					end, _ := attribute("end")
					word = &Word{At: begin, End: end}
				}
			}
		case xml.EndElement:
			switch {
			case skip > 0:
				skip--
			case t.Name.Local == "span" && word != nil:
				words, word = append(words, *word), nil
			case t.Name.Local == "p" && inside:
				if line := strings.TrimSpace(text.String()); line != "" {
					lines = append(lines, Line{At: at, Text: line, Words: words})
				}
				inside = false
			}
		case xml.CharData:
			if inside && skip == 0 {
				add(string(t))
			}
		}
	}
	return timed(lines), nil
}

// clockSeconds reads "83.4s", "1:23.45" or "00:01:23.450".
func clockSeconds(value string) (float64, bool) {
	value = strings.TrimSuffix(strings.TrimSpace(value), "s")
	total := 0.0
	parts := strings.Split(value, ":")
	if len(parts) > 3 {
		return 0, false
	}
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return 0, false
		}
		total = total*60 + n
	}
	return total, true
}

// kugou finds the recording by its length and title, then downloads its KRC
// words.
func kugou(ctx context.Context, client *http.Client, h Hosts, q Query) (Lyrics, error) {
	title, artist, ok := q.asked()
	if !ok || q.duration() == "" {
		return Lyrics{}, nil
	}
	var songs struct {
		Data struct {
			Info []struct {
				Hash     string  `json:"hash"`
				Duration float64 `json:"duration"`
				Name     string  `json:"songname"`
				Singer   string  `json:"singername"`
			} `json:"info"`
		} `json:"data"`
	}
	search := url.Values{"keyword": {title + " " + artist}, "page": {"1"}, "pagesize": {"5"}}
	if err := fetch(ctx, client, h.KuGouSongs+"/api/v3/search/song?"+search.Encode(), &songs); err != nil {
		return Lyrics{}, err
	}
	hash := ""
	for _, s := range songs.Data.Info {
		// The same length, title and singer: another song's words are worse
		// than none.
		like := func(a, b string) bool {
			a, b = letters(a), letters(b)
			return a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a))
		}
		if math.Abs(s.Duration-q.Seconds) <= 4 && like(mainTitle(s.Name), title) && like(s.Singer, artist) {
			hash = s.Hash
			break
		}
	}
	if hash == "" {
		return Lyrics{}, nil
	}
	var found struct {
		Candidates []struct {
			ID  string `json:"id"`
			Key string `json:"accesskey"`
		} `json:"candidates"`
	}
	look := url.Values{"ver": {"1"}, "man": {"yes"}, "client": {"pc"}, "keyword": {title + "-" + artist}, "hash": {hash}}
	if err := fetch(ctx, client, h.KuGouLyrics+"/search?"+look.Encode(), &found); err != nil || len(found.Candidates) == 0 {
		return Lyrics{}, err
	}
	get := url.Values{"ver": {"1"}, "client": {"pc"}, "fmt": {"krc"}, "charset": {"utf8"},
		"id": {found.Candidates[0].ID}, "accesskey": {found.Candidates[0].Key}}
	var file struct {
		Content string `json:"content"`
	}
	if err := fetch(ctx, client, h.KuGouLyrics+"/download?"+get.Encode(), &file); err != nil || file.Content == "" {
		return Lyrics{}, err
	}
	text, err := openKRC(file.Content)
	if err != nil {
		return Lyrics{}, err
	}
	return parseKRC(text, title), nil
}

// krcKey is the fixed key KuGou's lyric files have long been scrambled with.
var krcKey = []byte{0x40, 0x47, 0x61, 0x77, 0x5e, 0x32, 0x74, 0x47, 0x51, 0x36, 0x31, 0x2d, 0xce, 0xd2, 0x6e, 0x69}

// openKRC undoes a downloaded file: base64, a four-byte mark, the key, zlib.
func openKRC(content string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(content)
	if err != nil || len(raw) <= 4 {
		return "", errors.New("the lyrics could not be read")
	}
	body := raw[4:]
	for i := range body {
		body[i] ^= krcKey[i%len(krcKey)]
	}
	unpack, err := zlib.NewReader(bytes.NewReader(body))
	if err != nil {
		return "", errors.New("the lyrics could not be read")
	}
	defer unpack.Close()
	text, err := io.ReadAll(io.LimitReader(unpack, limit*4))
	if err != nil {
		return "", errors.New("the lyrics could not be read")
	}
	return string(text), nil
}

var (
	krcLine = regexp.MustCompile(`^\[(\d+),\d+\](.*)$`)
	krcWord = regexp.MustCompile(`<(\d+),(\d+),\d+>`)
)

// parseKRC reads "[start,length]<offset,length,0>word…" lines, without the
// title and credits KuGou puts first.
func parseKRC(text, title string) Lyrics {
	var lines []Line
	for _, raw := range strings.Split(text, "\n") {
		m := krcLine.FindStringSubmatch(strings.TrimSpace(raw))
		if m == nil {
			continue
		}
		at, err := strconv.ParseFloat(m[1], 64)
		words := strings.TrimSpace(krcWord.ReplaceAllString(m[2], ""))
		if err != nil || words == "" {
			continue
		}
		heading := len(lines) == 0 && (strings.ContainsAny(words, ":：") ||
			strings.Contains(words, " - ") && strings.Contains(letters(words), letters(title)))
		if !heading {
			lines = append(lines, Line{At: at / 1000, Text: words, Words: krcWords(m[2], at)})
		}
	}
	return timed(lines)
}

// krcWords reads a line's words, each timed from the line's start.
func krcWords(line string, start float64) []Word {
	tags := krcWord.FindAllStringSubmatchIndex(line, -1)
	var words []Word
	for i, m := range tags {
		offset, _ := strconv.ParseFloat(line[m[2]:m[3]], 64)
		length, _ := strconv.ParseFloat(line[m[4]:m[5]], 64)
		until := len(line)
		if i+1 < len(tags) {
			until = tags[i+1][0]
		}
		words = append(words, Word{At: (start + offset) / 1000, End: (start + offset + length) / 1000, Text: line[m[1]:until]})
	}
	return words
}

func simpMusic(ctx context.Context, client *http.Client, mirrors []string, q Query) (Lyrics, error) {
	if q.Video == "" {
		return Lyrics{}, nil
	}
	var last error
	for _, mirror := range mirrors {
		var reply struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		turn, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := fetch(turn, client, mirror+"/v1/"+url.PathEscape(q.Video), &reply)
		cancel()
		if err != nil {
			last = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		var tracks []struct {
			Seconds float64 `json:"durationSeconds"`
			Rich    string  `json:"richSyncLyrics"`
			Synced  string  `json:"syncedLyrics"`
			Plain   string  `json:"plainLyric"`
		}
		if reply.Type != "success" || json.Unmarshal(reply.Data, &tracks) != nil {
			return Lyrics{}, nil
		}
		for _, t := range tracks {
			if q.Seconds > 0 && t.Seconds > 0 && math.Abs(t.Seconds-q.Seconds) > 4 {
				continue
			}
			// The words' own times first.
			if rich := Parse(t.Rich); rich.Synced {
				return rich, nil
			}
			if t.Synced != "" {
				return Parse(t.Synced), nil
			}
			return Parse(t.Plain), nil
		}
		return Lyrics{}, nil
	}
	return Lyrics{}, last
}
