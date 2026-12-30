package imports

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"strings"
	"testing"

	"museflow/internal/ytm"
)

func TestAPlaylistSurvivesItsShareCode(t *testing.T) {
	code, err := EncodeShare("Evening — সন্ধ্যা", []SharedSong{
		{Title: "First", Artist: "A", Album: "B", VideoID: "abcdefghij1", Seconds: 225, Image: "https://i.ytimg.com/x.jpg"},
		{Title: "A file on this PC", Artist: "C"},
		{Title: "Second", Artist: "D", VideoID: "abcdefghij2", Seconds: 61},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Sent inside a message, with words around it.
	name, songs, err := DecodeShare("Here you go:\n" + code + "\nEnjoy!")
	if err != nil || name != "Evening — সন্ধ্যা" || len(songs) != 2 {
		t.Fatal(err, name, len(songs))
	}
	if songs[0].Seconds != 225 || songs[1].VideoID != "abcdefghij2" || songs[0].Image == "" {
		t.Fatalf("%+v", songs)
	}
}

// A code as the phone app writes it: absent fields are null, and songs that
// were files on the phone are left out.
func TestThePhonesShareCodeIsRead(t *testing.T) {
	json := `{"schemaVersion":1,"name":"Road","tracks":[
		{"title":"Song","artist":"X","album":"","duration":"3:05","imageUrl":null,"sourceId":"abcdefghij3","sourceType":"YOUTUBE_MUSIC","albumId":null,"artistId":null},
		{"title":"Local","artist":"Y","album":"","duration":"1:00","sourceId":"content://media/1","sourceType":"LOCAL_DEVICE"}]}`
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	w.Write([]byte(json))
	w.Close()
	name, songs, err := DecodeShare("museflow-playlist:v1:" + base64.RawURLEncoding.EncodeToString(packed.Bytes()))
	if err != nil || name != "Road" || len(songs) != 1 || songs[0].Seconds != 185 || songs[0].Image != "" {
		t.Fatal(err, name, songs)
	}
}

func TestABadShareCodeIsRefused(t *testing.T) {
	good, _ := EncodeShare("x", []SharedSong{{Title: "a", VideoID: "abcdefghij1"}})
	for _, code := range []string{"", "hello", "museflow-playlist:v1:", "museflow-playlist:v1:!!!!", good[:len(good)-12],
		"museflow-playlist:v1:" + strings.Repeat("A", maxShareCode)} {
		if _, _, err := DecodeShare(code); err == nil {
			t.Errorf("accepted %.40q", code)
		}
	}
	if _, err := EncodeShare("x", []SharedSong{{Title: "only a file"}}); err == nil {
		t.Error("a list of files was shared")
	}
}

func TestMessagesMixesAndTrackLists(t *testing.T) {
	kind, id := FindLink("Road trip\nhttps://music.youtube.com/playlist?list=PLabc_123")
	if kind != YouTubePlaylist || id != "PLabc_123" {
		t.Error(kind, id)
	}
	for link, want := range map[string]struct {
		kind Kind
		id   string
	}{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ": {YouTubeMix, "dQw4w9WgXcQ"},
		"https://music.youtube.com/playlist?list=RDAMVMabcdefghij1":      {YouTubeMix, "abcdefghij1"},
		"https://music.youtube.com/playlist?list=RDCLAK5uy_kmPRjHDEC":    {YouTubePlaylist, "RDCLAK5uy_kmPRjHDEC"},
	} {
		if kind, id := ParseLink(link); kind != want.kind || id != want.id {
			t.Errorf("%s gave %d %q", link, kind, id)
		}
	}
	got := SpotifyTracks("https://open.spotify.com/track/11dFghVXANMlKmJXsNCbNl\nhttps://open.spotify.com/track/0000000000abcdefghij?si=1 " +
		"https://open.spotify.com/track/11dFghVXANMlKmJXsNCbNl https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M")
	if len(got) != 2 {
		t.Error(got)
	}
}

// A single song's page names its artists apart from the list's.
func TestASpotifySongKeepsItsArtist(t *testing.T) {
	page := []byte(`<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"state":{"data":{"entity":
		{"title":"Cut To The Feeling","duration":207946,"artists":[{"name":"Carly Rae Jepsen"}]}}}}}}</script>`)
	list, err := parseEmbed(page, "track", "x")
	if err != nil || len(list.Tracks) != 1 || len(list.Tracks[0].Artists) != 1 || list.Tracks[0].Artists[0] != "Carly Rae Jepsen" {
		t.Fatal(err, list.Tracks)
	}
}

func TestTablesOfSongs(t *testing.T) {
	list, err := ReadCSV("x", []byte("\ufeffTrack Name,Artist Name(s),Album Name,Track Duration (ms)\n"+
		"\"Say, Hello\",\"Earth\\, Wind & Fire, Someone\",A,185000\n,nobody,,\n"))
	if err != nil || len(list.Tracks) != 1 || list.Tracks[0].Title != "Say, Hello" || list.Tracks[0].Seconds != 185 ||
		len(list.Tracks[0].Artists) != 2 || list.Tracks[0].Artists[0] != "Earth, Wind & Fire" {
		t.Fatal(err, list.Tracks)
	}
	list, err = ReadCSV("y", []byte("title,artist,duration\nSong,Band,3:05\n"))
	if err != nil || list.Tracks[0].Seconds != 185 {
		t.Fatal(err, list.Tracks)
	}
	if _, err := ReadCSV("z", []byte("a,b\n1,2\n")); err == nil {
		t.Fatal("a table with no songs was read")
	}
}

// YouTube Music names a film's song after its film; a list made elsewhere does
// not. Other brackets mark another recording, which is not the song asked for.
func TestAFilmsNameInATitleIsIgnored(t *testing.T) {
	want := Track{Title: "Kesariya", Artists: []string{"Arijit Singh"}, Seconds: 268}
	found := func(title string) ytm.Item {
		return ytm.Item{Kind: ytm.Song, Title: title, Artist: "Pritam, Arijit Singh", Seconds: 268}
	}
	for _, title := range []string{`Kesariya (From "Brahmastra")`, `Kesariya [From "Brahmastra"]`, "Kesariya (from the film)"} {
		if !Same(found(title), want) {
			t.Errorf("%s was not matched", title)
		}
	}
	for _, title := range []string{"Kesariya (Remix)", "Kesariya (Live)", "Kesariya (Away From Home)", "Kesariya (Fromage)",
		`Kesariya (Remix) (From "Brahmastra")`} {
		if Same(found(title), want) {
			t.Errorf("%s was matched", title)
		}
	}
	// The artist and the length still have to agree.
	other := found(`Kesariya (From "Brahmastra")`)
	other.Artist = "Somebody Else"
	if Same(other, want) {
		t.Error("another singer's song was matched")
	}
	other = found(`Kesariya (From "Brahmastra")`)
	other.Seconds = 200
	if Same(other, want) {
		t.Error("a song of another length was matched")
	}
}
