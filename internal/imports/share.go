package imports

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// A share code holds a whole playlist as text, so that it can be sent in a
// message and needs no server. It is the phone app's format, so a code made on
// one opens on the other.

const (
	sharePrefix = "museflow-playlist:v1:"
	// The phone app's limits: what it will read, and what it will send.
	maxShareCode  = 384 * 1024
	maxShareSend  = 128 * 1024
	maxShareJSON  = 4 << 20
	maxShareSongs = 2000
	maxShareField = 16384
)

type shareTrack struct {
	Title      string  `json:"title"`
	Artist     string  `json:"artist"`
	Album      string  `json:"album"`
	Duration   string  `json:"duration"`
	ImageURL   *string `json:"imageUrl"`
	SourceID   *string `json:"sourceId"`
	SourceType *string `json:"sourceType"`
	AlbumID    *string `json:"albumId"`
	ArtistID   *string `json:"artistId"`
}

type shared struct {
	SchemaVersion int          `json:"schemaVersion"`
	Name          string       `json:"name"`
	Tracks        []shareTrack `json:"tracks"`
}

// SharedSong is one song of a shared playlist. Only songs that can be played
// elsewhere, which have a VideoID, are shared.
type SharedSong struct {
	Title, Artist, Album, Image, VideoID, AlbumID, ArtistID string
	Seconds                                                 float64
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func clockText(seconds float64) string {
	total := int(seconds + 0.5)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// HasShareCode says text holds a share code somewhere, as a whole message
// with one in it does.
func HasShareCode(text string) bool { return strings.Contains(text, sharePrefix) }

// EncodeShare makes the code of a playlist.
func EncodeShare(name string, songs []SharedSong) (string, error) {
	tooLarge := errors.New("this playlist is too large for a share code")
	if len(songs) > maxShareSongs {
		return "", tooLarge
	}
	out := shared{SchemaVersion: 1, Name: name, Tracks: []shareTrack{}}
	source := "YOUTUBE_MUSIC"
	for _, s := range songs {
		if s.VideoID == "" {
			continue
		}
		out.Tracks = append(out.Tracks, shareTrack{Title: s.Title, Artist: s.Artist, Album: s.Album,
			Duration: clockText(s.Seconds), ImageURL: optional(s.Image), SourceID: optional(s.VideoID), SourceType: &source,
			AlbumID: optional(s.AlbumID), ArtistID: optional(s.ArtistID)})
	}
	if len(out.Tracks) == 0 {
		return "", errors.New("only songs from YouTube Music can be shared; this playlist has files from this PC")
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	code := sharePrefix + base64.RawURLEncoding.EncodeToString(packed.Bytes())
	if len(data) > maxShareJSON || len(code) > maxShareSend {
		return "", tooLarge
	}
	return code, nil
}

// DecodeShare reads the code found in text. It is somebody else's text: every
// size is bounded, and songs that are files on their device are left out.
func DecodeShare(text string) (name string, songs []SharedSong, err error) {
	unreadable := errors.New("that share code could not be read; copy the whole of it")
	if len(text) > maxShareCode {
		return "", nil, unreadable
	}
	_, payload, found := strings.Cut(text, sharePrefix)
	if !found {
		return "", nil, unreadable
	}
	// The code ends where the letters it is made of end.
	end := strings.IndexFunc(payload, func(r rune) bool {
		return !(r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	})
	if end >= 0 {
		payload = payload[:end]
	}
	packed, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", nil, unreadable
	}
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return "", nil, unreadable
	}
	data, err := io.ReadAll(io.LimitReader(r, maxShareJSON+1))
	if err != nil || len(data) > maxShareJSON {
		return "", nil, unreadable
	}
	var in shared
	if json.Unmarshal(data, &in) != nil || in.SchemaVersion != 1 || strings.TrimSpace(in.Name) == "" ||
		len(in.Name) > 512 || len(in.Tracks) > maxShareSongs {
		return "", nil, unreadable
	}
	for _, t := range in.Tracks {
		song := SharedSong{Title: t.Title, Artist: t.Artist, Album: t.Album, Image: deref(t.ImageURL), VideoID: deref(t.SourceID),
			AlbumID: deref(t.AlbumID), ArtistID: deref(t.ArtistID), Seconds: seconds(t.Duration)}
		longest := max(len(song.Title), len(song.Artist), len(song.Album), len(song.Image), len(song.AlbumID), len(song.ArtistID))
		if song.Title == "" || longest > maxShareField || deref(t.SourceType) == "LOCAL_DEVICE" || !validVideo(song.VideoID) {
			continue
		}
		if !strings.HasPrefix(song.Image, "https://") {
			song.Image = ""
		}
		songs = append(songs, song)
	}
	if len(songs) == 0 {
		return "", nil, errors.New("that playlist holds no song that can be played here")
	}
	return strings.TrimSpace(in.Name), songs, nil
}
