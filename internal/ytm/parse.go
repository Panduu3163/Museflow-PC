package ytm

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kind is what an item is.
type Kind string

// The kinds of item a page holds.
const (
	Song     Kind = "song"
	Album    Kind = "album"
	Artist   Kind = "artist"
	Playlist Kind = "playlist"
)

// Item is a song, album, artist or playlist. A song has a VideoID; the
// others have a BrowseID that opens them.
type Item struct {
	Kind      Kind
	VideoID   string
	BrowseID  string
	Title     string
	Subtitle  string
	Artist    string
	ArtistID  string
	Artists   []Credit
	Album     string
	AlbumID   string
	Thumbnail string
	Seconds   float64
	// Rank is the place on a chart, from 1; Move says whether it rose (1),
	// fell (-1) or stayed.
	Rank, Move int
	// SetID marks a song's place in a playlist the account can edit.
	SetID string
}

// Credit is one of a song's artists; ID is empty when they have no page here.
type Credit struct{ Name, ID string }

// Section is a titled row or list of items.
type Section struct {
	Title string
	Items []Item
}

// Chip is a mood or filter offered by the home page.
type Chip struct {
	Title, Params string
}

// Page is a browsed page: the home, an artist, an album or a playlist.
type Page struct {
	Title, Subtitle, Thumbnail string
	Chips                      []Chip
	Sections                   []Section
}

// Songs are the songs of all the sections, in order.
func (p Page) Songs() []Item {
	var out []Item
	for _, s := range p.Sections {
		for _, item := range s.Items {
			if item.Kind == Song {
				out = append(out, item)
			}
		}
	}
	return out
}

// The answers are deeply nested and change shape from page to page, so they
// are searched by the names of their parts rather than decoded into types.

const depthLimit = 80

func at(v any, path ...any) any {
	for _, step := range path {
		switch s := step.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[s]
		case int:
			list, _ := v.([]any)
			if s < 0 {
				s += len(list)
			}
			if s < 0 || s >= len(list) {
				return nil
			}
			v = list[s]
		}
	}
	return v
}

func str(v any, path ...any) string {
	s, _ := at(v, path...).(string)
	return s
}

func list(v any, path ...any) []any {
	l, _ := at(v, path...).([]any)
	return l
}

// text joins the runs of a text value.
func text(v any) string {
	if s := str(v, "simpleText"); s != "" {
		return clean(s)
	}
	var out strings.Builder
	for _, run := range list(v, "runs") {
		out.WriteString(str(run, "text"))
	}
	return clean(out.String())
}

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return strings.TrimSpace(s)
}

// walk visits every object, in a fixed order, until visit says it has dealt
// with what is inside.
func walk(v any, depth int, visit func(key string, value map[string]any) bool) {
	if depth > depthLimit {
		return
	}
	switch value := v.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(value)) {
			if inner, ok := value[key].(map[string]any); ok && visit(key, inner) {
				continue
			}
			walk(value[key], depth+1, visit)
		}
	case []any:
		for _, inner := range value {
			walk(inner, depth+1, visit)
		}
	}
}

// find returns the first object stored under name.
func find(v any, name string) map[string]any {
	var found map[string]any
	walk(v, 0, func(key string, value map[string]any) bool {
		if found != nil {
			return true
		}
		if key == name {
			found = value
			return true
		}
		return false
	})
	return found
}

var clockText = regexp.MustCompile(`^(\d{1,2}:)?\d{1,2}:\d{2}$`)

func duration(s string) float64 {
	if !clockText.MatchString(s) {
		return 0
	}
	total := 0.0
	for _, part := range strings.Split(s, ":") {
		n, _ := strconv.Atoi(part)
		total = total*60 + float64(n)
	}
	return total
}

var (
	sized  = regexp.MustCompile(`=w\d+-h\d+[^/]*$`)
	square = regexp.MustCompile(`=s\d+[^/]*$`)
)

// thumbnail takes the largest picture offered and asks Google's picture
// server for a sharp one.
func thumbnail(v any) string {
	var best string
	walk(map[string]any{"root": v}, 0, func(key string, value map[string]any) bool {
		if best != "" {
			return true
		}
		if thumbs := list(value, "thumbnails"); len(thumbs) > 0 {
			best = str(thumbs, -1, "url")
			return true
		}
		return false
	})
	if strings.HasPrefix(best, "//") {
		best = "https:" + best
	}
	if strings.Contains(best, "googleusercontent.com") || strings.Contains(best, "ggpht.com") {
		best = sized.ReplaceAllString(best, "=w544-h544-l90-rj")
		best = square.ReplaceAllString(best, "=s544")
	}
	return best
}

func kindOfBrowse(id, pageType string) Kind {
	switch {
	case pageType == "MUSIC_PAGE_TYPE_ALBUM" || pageType == "MUSIC_PAGE_TYPE_AUDIOBOOK" || strings.HasPrefix(id, "MPRE"):
		return Album
	case pageType == "MUSIC_PAGE_TYPE_ARTIST" || strings.HasPrefix(id, "UC"):
		return Artist
	case pageType == "MUSIC_PAGE_TYPE_PLAYLIST" || strings.HasPrefix(id, "VL") || strings.HasPrefix(id, "PL"):
		return Playlist
	}
	return ""
}

func pageType(browse any) string {
	return str(browse, "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType")
}

// credits reads the artist, album and length out of the runs under a title.
func (item *Item) credits(runs []any) {
	var artists []string
	var credits []Credit
	for _, run := range runs {
		t := clean(str(run, "text"))
		browse := at(run, "navigationEndpoint", "browseEndpoint")
		id := str(browse, "browseId")
		switch kind := kindOfBrowse(id, pageType(browse)); {
		case kind == Artist:
			artists = append(artists, t)
			credit := Credit{Name: t}
			if ValidID(id) {
				credit.ID = id
			}
			credits = append(credits, credit)
			if item.ArtistID == "" && ValidID(id) {
				item.ArtistID = id
			}
		case kind == Album && ValidID(id):
			item.Album, item.AlbumID = t, id
		case clockText.MatchString(t):
			item.Seconds = duration(t)
		}
	}
	if len(artists) > 0 {
		item.Artist = strings.Join(artists, ", ")
		item.Artists = credits
	}
}

// plainArtist takes the artist from the text of the subtitle when it is not a
// link: "Song • Name • Album • 3:20".
func (item *Item) plainArtist() {
	if item.Artist != "" || item.Kind != Song {
		return
	}
	for _, part := range strings.Split(item.Subtitle, "•") {
		part = strings.TrimSpace(part)
		switch {
		case part == "" || part == "Song" || part == "Video" || clockText.MatchString(part):
		case strings.HasSuffix(part, " views") || strings.HasSuffix(part, " plays") || strings.HasSuffix(part, " likes"):
		default:
			item.Artist = part
			return
		}
	}
}

// open fills in where an item leads from its navigation endpoint.
func (item *Item) open(endpoint any) {
	if id := str(endpoint, "watchEndpoint", "videoId"); ValidID(id) && item.VideoID == "" {
		item.VideoID = id
	}
	browse := at(endpoint, "browseEndpoint")
	if id := str(browse, "browseId"); ValidID(id) {
		if kind := kindOfBrowse(id, pageType(browse)); kind != "" {
			item.BrowseID, item.Kind = id, kind
		}
	}
}

func (item Item) done() (Item, bool) {
	if item.BrowseID == "" && item.VideoID != "" {
		item.Kind = Song
	}
	if item.Kind != Song {
		item.VideoID = ""
	}
	item.plainArtist()
	ok := item.Title != "" && (item.Kind == Song && item.VideoID != "" || item.Kind != Song && item.BrowseID != "")
	return item, ok
}

// parseItem reads one of the renderers that show a single thing.
func parseItem(key string, r map[string]any) (Item, bool) {
	var item Item
	switch key {
	case "musicResponsiveListItemRenderer":
		var rest []any
		for i, column := range list(r, "flexColumns") {
			t := at(column, "musicResponsiveListItemFlexColumnRenderer", "text")
			if i == 0 {
				item.Title = text(t)
				item.open(at(t, "runs", 0, "navigationEndpoint"))
				continue
			}
			rest = append(rest, list(t, "runs")...)
			if i == 1 {
				item.Subtitle = text(t)
			}
		}
		for _, column := range list(r, "fixedColumns") {
			item.Seconds = duration(text(at(column, "musicResponsiveListItemFixedColumnRenderer", "text")))
		}
		if id := str(r, "playlistItemData", "videoId"); ValidID(id) {
			item.VideoID = id
		}
		if id := str(r, "playlistItemData", "playlistSetVideoId"); ValidID(id) {
			item.SetID = id
		}
		if item.VideoID == "" {
			item.open(at(r, "overlay", "musicItemThumbnailOverlayRenderer", "content", "musicPlayButtonRenderer", "playNavigationEndpoint"))
		}
		item.open(at(r, "navigationEndpoint"))
		item.credits(rest)
		item.Thumbnail = thumbnail(r["thumbnail"])
		index := at(r, "customIndexColumn", "musicCustomIndexColumnRenderer")
		item.Rank, _ = strconv.Atoi(text(at(index, "text")))
		switch str(index, "icon", "iconType") {
		case "ARROW_DROP_UP":
			item.Move = 1
		case "ARROW_DROP_DOWN":
			item.Move = -1
		}
	case "musicTwoRowItemRenderer":
		item.Title = text(r["title"])
		item.Subtitle = text(r["subtitle"])
		item.open(r["navigationEndpoint"])
		item.credits(list(r, "subtitle", "runs"))
		item.Thumbnail = thumbnail(r["thumbnailRenderer"])
	case "playlistPanelVideoRenderer":
		item.Title = text(r["title"])
		item.VideoID = str(r, "videoId")
		if !ValidID(item.VideoID) {
			item.VideoID = ""
		}
		item.Subtitle = text(r["longBylineText"])
		item.credits(list(r, "longBylineText", "runs"))
		item.Seconds = duration(text(r["lengthText"]))
		item.Thumbnail = thumbnail(r["thumbnail"])
	case "musicCardShelfRenderer":
		item.Title = text(r["title"])
		item.Subtitle = text(r["subtitle"])
		item.open(at(r, "title", "runs", 0, "navigationEndpoint"))
		item.credits(list(r, "subtitle", "runs"))
		item.Thumbnail = thumbnail(r["thumbnail"])
	default:
		return Item{}, false
	}
	return item.done()
}

func isItem(key string) bool {
	return key == "musicResponsiveListItemRenderer" || key == "musicTwoRowItemRenderer" || key == "playlistPanelVideoRenderer"
}

// items collects the items below v, once each.
func items(v any) []Item {
	var out []Item
	seen := map[string]bool{}
	walk(v, 0, func(key string, value map[string]any) bool {
		if !isItem(key) {
			return false
		}
		if item, ok := parseItem(key, value); ok && !seen[item.VideoID+item.BrowseID] {
			seen[item.VideoID+item.BrowseID] = true
			out = append(out, item)
		}
		return true
	})
	return out
}

func sectionTitle(r map[string]any) string {
	if t := text(r["title"]); t != "" {
		return t
	}
	if header := find(r["header"], "title"); header != nil {
		return text(header)
	}
	return ""
}

// sections splits a page into its titled rows and lists.
func sections(root any) []Section {
	var out []Section
	// Search results come one to a wrapper; they are gathered into one list.
	loose := -1
	walk(root, 0, func(key string, r map[string]any) bool {
		switch key {
		case "itemSectionRenderer":
			if len(list(r, "contents")) > 0 && at(r, "contents", 0, "musicResponsiveListItemRenderer") != nil {
				if loose < 0 {
					loose = len(out)
					out = append(out, Section{})
				}
				out[loose].Items = append(out[loose].Items, items(r)...)
				if len(out[loose].Items) == 0 {
					out, loose = out[:loose], -1
				}
				return true
			}
			return false
		case "musicCardShelfRenderer":
			// The best match of a search, with a few songs under it.
			if item, ok := parseItem(key, r); ok {
				top := Section{Title: "Top result", Items: []Item{item}}
				top.Items = append(top.Items, items(r["contents"])...)
				out = append(out, top)
			}
			return true
		case "musicShelfRenderer", "musicCarouselShelfRenderer", "musicPlaylistShelfRenderer", "gridRenderer":
			if found := items(r); len(found) > 0 {
				out = append(out, Section{Title: sectionTitle(r), Items: found})
			}
			return true
		}
		return false
	})
	return out
}

func parsePage(root map[string]any) Page {
	page := Page{Sections: sections(root)}
	for _, name := range []string{"musicResponsiveHeaderRenderer", "musicImmersiveHeaderRenderer", "musicDetailHeaderRenderer", "musicVisualHeaderRenderer"} {
		header := find(root, name)
		if header == nil {
			continue
		}
		page.Title = text(header["title"])
		page.Subtitle = text(header["subtitle"])
		if by := text(header["straplineTextOne"]); by != "" {
			page.Subtitle = by + " • " + page.Subtitle
		}
		if page.Thumbnail = thumbnail(header["thumbnail"]); page.Thumbnail == "" {
			page.Thumbnail = thumbnail(header["foregroundThumbnail"])
		}
		break
	}
	walk(root, 0, func(key string, r map[string]any) bool {
		if key != "chipCloudChipRenderer" {
			return false
		}
		chip := Chip{Title: text(r["text"]), Params: str(r, "navigationEndpoint", "browseEndpoint", "params")}
		if chip.Title != "" && chip.Params != "" {
			page.Chips = append(page.Chips, chip)
		}
		return true
	})
	return page
}
