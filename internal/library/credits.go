package library

import "strings"

// Credit is one of the artists of a song. ID is the address of their page,
// when it is known.
type Credit struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

// Names splits a line such as "A, B & C" or "A feat. B" into the artists, for
// songs that came with nothing but that line. A comma before "The" belongs to
// the name, as in "Tyler, The Creator".
func Names(line string) []string {
	for _, word := range []string{" feat. ", " Feat. ", " ft. ", " Ft. ", " featuring ", "; ", ";", " & ", " • "} {
		line = strings.ReplaceAll(line, word, "\x00")
	}
	var out []string
	for _, part := range strings.Split(line, "\x00") {
		var names []string
		for i, name := range strings.Split(part, ", ") {
			if i > 0 && (strings.HasPrefix(name, "The ") || strings.HasPrefix(name, "Jr.")) {
				names[len(names)-1] += ", " + name
				continue
			}
			names = append(names, name)
		}
		for _, name := range names {
			if name = strings.TrimSpace(name); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// Credits are the song's artists one by one: as listed with it, or else read
// from its artist line.
func (t Track) Credits() []Credit {
	if len(t.Artists) > 0 {
		return t.Artists
	}
	names := Names(t.Artist)
	if len(names) <= 1 {
		return []Credit{{Name: t.Artist, ID: t.ArtistID}}
	}
	out := make([]Credit, len(names))
	for i, name := range names {
		out[i] = Credit{Name: name}
	}
	// The page kept with an online song is its first artist's.
	out[0].ID = t.ArtistID
	return out
}

// SetCredits keeps the artists of a song once they are known.
func (l *Library) SetCredits(id int, credits []Credit) {
	l.change(id, func(t *Track) { t.Artists = credits })
}
