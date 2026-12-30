package imports

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Tools that export a Spotify or other playlist write it as a table of songs.
// The columns are found by their headings, which differ between tools:
// Exportify writes "Track Name" and "Artist Name(s)", others "title" and
// "artist".

const csvRows = 5000

// ReadCSV reads such a table. name is what to call the list.
func ReadCSV(name string, data []byte) (List, error) {
	unreadable := errors.New("that file has no columns for a song's title and artist")
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	head, err := r.Read()
	if err != nil {
		return List{}, unreadable
	}
	column := func(names ...string) int {
		for _, want := range names {
			if i := slices.IndexFunc(head, func(h string) bool { return strings.EqualFold(strings.TrimSpace(h), want) }); i >= 0 {
				return i
			}
		}
		return -1
	}
	title := column("Track Name", "Title", "Song", "Song Name", "Track")
	artist := column("Artist Name(s)", "Artist Name", "Artist", "Artists")
	album := column("Album Name", "Album")
	milliseconds := column("Track Duration (ms)", "Duration (ms)", "Duration_ms")
	length := column("Duration", "Length")
	if title < 0 || artist < 0 {
		return List{}, unreadable
	}
	field := func(row []string, i int) string {
		if i < 0 || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	out := List{Name: name}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(out.Tracks) == csvRows {
			out.Note = "Not all of the file could be read."
			break
		}
		t := Track{Title: field(row, title), Album: field(row, album), Artists: csvArtists(field(row, artist))}
		if t.Title == "" {
			continue
		}
		if n, err := strconv.ParseFloat(field(row, milliseconds), 64); err == nil && n > 0 {
			t.Seconds = n / 1000
		} else {
			t.Seconds = seconds(field(row, length))
		}
		out.Tracks = append(out.Tracks, t)
	}
	if len(out.Tracks) == 0 {
		return List{}, errors.New("that file holds no songs")
	}
	return out, nil
}

// csvArtists splits a cell of artists. A comma that is part of a name is
// written "\," by Exportify.
func csvArtists(cell string) []string {
	const comma = "\x00"
	var out []string
	for _, name := range strings.FieldsFunc(strings.ReplaceAll(cell, `\,`, comma), func(r rune) bool { return r == ',' || r == ';' }) {
		if name = strings.TrimSpace(strings.ReplaceAll(name, comma, ",")); name != "" {
			out = append(out, name)
		}
	}
	return out
}
