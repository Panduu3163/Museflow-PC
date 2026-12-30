package imports

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// A backup made by the MuseFlow Android app: one JSON document, versions 1 to
// 4. Its settings are deliberately not read.

// PhoneSong is a song as the phone keeps it.
type PhoneSong struct {
	// VideoID is set for songs from YouTube Music; a file that was on the
	// phone has none.
	VideoID  string
	Title    string
	Artist   string
	Album    string
	Seconds  float64
	Image    string
	ArtistID string
	AlbumID  string
	// Liked, Played and Plays say what the phone knew about it.
	Liked bool
	Plays int
}

// PhonePlaylist is a playlist from the phone.
type PhonePlaylist struct {
	Name, Source string
	Songs        []int // indexes into PhoneBackup.Songs
}

// PhoneArtist is a followed artist.
type PhoneArtist struct {
	ID, Name, Image string
	Added           time.Time
}

// PhoneAlbum is a saved album.
type PhoneAlbum struct {
	ID, Title, Artist, Image string
	Added                    time.Time
}

// PhonePlay is one listen.
type PhonePlay struct {
	Song    int
	At      time.Time
	Seconds float64
}

// PhoneBackup is what a phone backup holds that the PC can use.
type PhoneBackup struct {
	Songs     []PhoneSong
	Playlists []PhonePlaylist
	Artists   []PhoneArtist
	Albums    []PhoneAlbum
	Plays     []PhonePlay
}

// The phone app itself accepts no more than this.
const phoneLimit = 32 << 20

// ErrNotPhoneBackup means the file is something else.
var ErrNotPhoneBackup = errors.New("that is not a MuseFlow phone backup")

type phoneTrack struct {
	Key        string  `json:"key"`
	Title      string  `json:"title"`
	Artist     string  `json:"artist"`
	Album      string  `json:"album"`
	Duration   any     `json:"duration"`
	ImageURL   *string `json:"imageUrl"`
	SourceID   *string `json:"sourceId"`
	SourceType *string `json:"sourceType"`
	AlbumID    *string `json:"albumId"`
	ArtistID   *string `json:"artistId"`
	PlayedAt   int64   `json:"playedAt"`
	PlayCount  int     `json:"playCount"`
}

func deref(s *string) string {
	if s == nil || *s == "null" {
		return ""
	}
	return *s
}

// seconds reads "3:45", "1:02:03" or a plain number of seconds.
func seconds(v any) float64 {
	switch d := v.(type) {
	case float64:
		return max(0, d)
	case string:
		total := 0.0
		for _, part := range strings.Split(d, ":") {
			n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
			if err != nil || n < 0 {
				return 0
			}
			total = total*60 + n
		}
		return total
	}
	return 0
}

func validVideo(id string) bool { return len(id) == 11 && plainID.MatchString(id) }

// songOf turns the phone's record into a song, and the name the backup knows
// it by.
func songOf(t phoneTrack) (PhoneSong, string) {
	id := deref(t.SourceID)
	if id == "" {
		id, _ = strings.CutPrefix(t.Key, "yt:")
	}
	s := PhoneSong{Title: strings.TrimSpace(t.Title), Artist: strings.TrimSpace(t.Artist), Album: t.Album, Seconds: seconds(t.Duration),
		Image: deref(t.ImageURL), ArtistID: deref(t.ArtistID), AlbumID: deref(t.AlbumID)}
	if deref(t.SourceType) != "LOCAL_DEVICE" && validVideo(id) && !strings.HasPrefix(t.Key, "local:") {
		s.VideoID = id
	}
	if !strings.HasPrefix(s.Image, "https://") {
		s.Image = ""
	}
	name := "title:" + strings.ToLower(s.Title+"\x00"+s.Artist)
	if s.VideoID != "" {
		name = "yt:" + s.VideoID
	}
	return s, name
}

// ReadPhoneBackup reads a backup file from the phone app.
func ReadPhoneBackup(file string) (PhoneBackup, error) {
	var out PhoneBackup
	f, err := os.Open(file)
	if err != nil {
		return out, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, phoneLimit+1))
	if err != nil || len(raw) > phoneLimit {
		return out, ErrNotPhoneBackup
	}
	var doc struct {
		Version   float64       `json:"schemaVersion"`
		Liked     *[]phoneTrack `json:"likedSongs"`
		Playlists *[]struct {
			Name     string       `json:"name"`
			RemoteID *string      `json:"remoteId"`
			Created  int64        `json:"createdAt"`
			Tracks   []phoneTrack `json:"tracks"`
		} `json:"playlists"`
		Artists []struct {
			ID    string  `json:"artistId"`
			Name  string  `json:"name"`
			Image *string `json:"imageUrl"`
			Added int64   `json:"followedAt"`
		} `json:"followedArtists"`
		Albums []struct {
			ID     string  `json:"albumId"`
			Title  string  `json:"title"`
			Artist string  `json:"artist"`
			Image  *string `json:"imageUrl"`
			Added  int64   `json:"savedAt"`
		} `json:"savedAlbums"`
		History []phoneTrack `json:"playbackHistory"`
		Events  []struct {
			Key      string `json:"trackKey"`
			At       int64  `json:"playedAt"`
			Listened int64  `json:"listenedMs"`
		} `json:"playbackEvents"`
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	if json.Unmarshal(raw, &doc) != nil || doc.Liked == nil || doc.Playlists == nil {
		return out, ErrNotPhoneBackup
	}
	if doc.Version < 1 || doc.Version > 4 {
		return out, errors.New("this backup was made by a newer phone app than MuseFlow PC understands")
	}
	index := map[string]int{}
	keys := map[string]int{} // the backup's own key of a song
	add := func(t phoneTrack) int {
		song, name := songOf(t)
		if song.Title == "" {
			return -1
		}
		i, ok := index[name]
		if !ok {
			i = len(out.Songs)
			index[name] = i
			out.Songs = append(out.Songs, song)
		}
		if t.Key != "" {
			keys[t.Key] = i
		}
		return i
	}
	for _, t := range *doc.Liked {
		if i := add(t); i >= 0 {
			out.Songs[i].Liked = true
		}
	}
	for _, p := range *doc.Playlists {
		list := PhonePlaylist{Name: p.Name, Source: "phone:" + deref(p.RemoteID)}
		if deref(p.RemoteID) == "" {
			list.Source = "phone:" + p.Name + "/" + strconv.FormatInt(p.Created, 10)
		}
		for _, t := range p.Tracks {
			if i := add(t); i >= 0 {
				list.Songs = append(list.Songs, i)
			}
		}
		out.Playlists = append(out.Playlists, list)
	}
	for _, a := range doc.Artists {
		out.Artists = append(out.Artists, PhoneArtist{ID: a.ID, Name: a.Name, Image: deref(a.Image), Added: time.UnixMilli(a.Added)})
	}
	for _, a := range doc.Albums {
		out.Albums = append(out.Albums, PhoneAlbum{ID: a.ID, Title: a.Title, Artist: a.Artist, Image: deref(a.Image), Added: time.UnixMilli(a.Added)})
	}
	type last struct {
		song int
		at   int64
	}
	var lasts []last
	for _, t := range doc.History {
		if i := add(t); i >= 0 {
			out.Songs[i].Plays = max(out.Songs[i].Plays, t.PlayCount)
			lasts = append(lasts, last{i, t.PlayedAt})
		}
	}
	heard := map[int]bool{}
	for _, e := range doc.Events {
		if i, ok := keys[e.Key]; ok && e.At > 0 {
			heard[i] = true
			out.Plays = append(out.Plays, PhonePlay{Song: i, At: time.UnixMilli(e.At), Seconds: float64(e.Listened) / 1000})
		}
	}
	// A song with no single plays recorded still has the time it was last
	// played.
	for _, l := range lasts {
		if !heard[l.song] && l.at > 0 {
			out.Plays = append(out.Plays, PhonePlay{Song: l.song, At: time.UnixMilli(l.at)})
		}
	}
	return out, nil
}
