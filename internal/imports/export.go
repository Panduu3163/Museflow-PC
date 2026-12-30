package imports

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Spotify's "Download your data" is a zip of JSON files. The playlists are in
// Playlist*.json and the liked songs in YourLibrary.json.

const exportLimit = 64 << 20

type exportPlaylists struct {
	Playlists []struct {
		Name  string `json:"name"`
		Items []struct {
			Track *struct {
				Name   string `json:"trackName"`
				Artist string `json:"artistName"`
				Album  string `json:"albumName"`
			} `json:"track"`
		} `json:"items"`
	} `json:"playlists"`
}

type exportLibrary struct {
	Tracks []struct {
		Artist string `json:"artist"`
		Album  string `json:"album"`
		Track  string `json:"track"`
	} `json:"tracks"`
}

func readExport(name string, data []byte) []List {
	lower := strings.ToLower(name)
	var out []List
	switch {
	case strings.HasPrefix(lower, "playlist") && strings.HasSuffix(lower, ".json"):
		var file exportPlaylists
		if json.Unmarshal(data, &file) != nil {
			return nil
		}
		for _, p := range file.Playlists {
			list := List{Name: strings.TrimSpace(p.Name), Source: "spotify:export:" + p.Name}
			for _, item := range p.Items {
				if t := item.Track; t != nil && t.Name != "" {
					list.Tracks = append(list.Tracks, Track{Title: t.Name, Artists: splitArtists(t.Artist), Album: t.Album})
				}
			}
			if list.Name != "" && len(list.Tracks) > 0 {
				out = append(out, list)
			}
		}
	case lower == "yourlibrary.json":
		var file exportLibrary
		if json.Unmarshal(data, &file) != nil {
			return nil
		}
		liked := List{Name: "Liked songs", Source: "spotify:export:liked", Liked: true}
		for _, t := range file.Tracks {
			if t.Track != "" {
				liked.Tracks = append(liked.Tracks, Track{Title: t.Track, Artists: splitArtists(t.Artist), Album: t.Album})
			}
		}
		if len(liked.Tracks) > 0 {
			out = append(out, liked)
		}
	}
	return out
}

// Export reads Spotify's data download: the zip, or one of its JSON files.
func Export(file string) ([]List, error) {
	none := errors.New("no Spotify playlists or liked songs were found in that file")
	var out []List
	if strings.EqualFold(filepath.Ext(file), ".zip") {
		archive, err := zip.OpenReader(file)
		if err != nil {
			return nil, errors.New("that zip could not be opened")
		}
		defer archive.Close()
		total := 0
		for _, entry := range archive.File {
			name := path.Base(entry.Name)
			if !strings.EqualFold(path.Ext(name), ".json") || entry.UncompressedSize64 > exportLimit {
				continue
			}
			r, err := entry.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(r, exportLimit))
			r.Close()
			// A small zip can unpack to a great deal.
			if total += len(data); total > 4*exportLimit {
				return nil, errors.New("that zip unpacks to more than a data download holds")
			}
			if err == nil {
				out = append(out, readExport(name, data)...)
			}
		}
	} else {
		info, err := os.Stat(file)
		if err != nil || info.Size() > exportLimit {
			return nil, none
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		out = readExport(filepath.Base(file), data)
	}
	if len(out) == 0 {
		return nil, none
	}
	return out, nil
}
