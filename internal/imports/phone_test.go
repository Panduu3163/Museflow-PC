package imports

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Shaped like a version 4 backup of the phone app, settings included.
const phoneBackup = `{
 "schemaVersion": 4, "settingsIncluded": true, "settings": {"theme": "DARK"}, "historyIncluded": true,
 "likedSongs": [
  {"key":"yt:dQw4w9WgXcQ","title":"Harbour","artist":"The Band","album":"Sea","duration":"3:21","imageUrl":"https://lh3.googleusercontent.com/x","likedAt":1,"sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","artistId":"UCx","albumId":null},
  {"key":"local:content://media/1","title":"On The Phone","artist":"Me","album":"","duration":"1:02:03","sourceId":"content://media/1","sourceType":"LOCAL_DEVICE"}
 ],
 "playlists": [{"name":"Road","createdAt":5,"remoteId":null,"isPinned":false,"tracks":[
  {"key":"yt:dQw4w9WgXcQ","title":"Harbour","artist":"The Band","duration":"3:21","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","addedAt":2},
  {"key":"yt:abcdefghijk","title":"Tide","artist":"The Band","duration":"2:00","sourceId":"abcdefghijk","sourceType":"YOUTUBE_MUSIC","addedAt":3}]}],
 "followedArtists": [{"artistId":"UCx","name":"The Band","imageUrl":null,"sourceType":"YOUTUBE_MUSIC","followedAt":7}],
 "savedAlbums": [{"albumId":"MPREb_1","title":"Sea","artist":"The Band","savedAt":9}],
 "playbackHistory": [
  {"key":"yt:dQw4w9WgXcQ","title":"Harbour","artist":"The Band","duration":"3:21","sourceId":"dQw4w9WgXcQ","sourceType":"YOUTUBE_MUSIC","playedAt":2000,"playCount":5},
  {"key":"yt:abcdefghijk","title":"Tide","artist":"The Band","duration":"2:00","sourceId":"abcdefghijk","sourceType":"YOUTUBE_MUSIC","playedAt":3000,"playCount":1}],
 "playbackEvents": [{"trackKey":"yt:dQw4w9WgXcQ","playedAt":1000,"listenedMs":60000},{"trackKey":"yt:dQw4w9WgXcQ","playedAt":2000,"listenedMs":30000}],
 "listeningSessions": []
}`

func TestPhoneBackupIsReadWithoutItsSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "museflow-backup.json")
	os.WriteFile(file, []byte(phoneBackup), 0o600)
	b, err := ReadPhoneBackup(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Songs) != 3 {
		t.Fatalf("songs: %+v", b.Songs)
	}
	harbour, onPhone := b.Songs[0], b.Songs[1]
	if harbour.VideoID != "dQw4w9WgXcQ" || !harbour.Liked || harbour.Seconds != 201 || harbour.Plays != 5 {
		t.Fatalf("got %+v", harbour)
	}
	if onPhone.VideoID != "" || onPhone.Seconds != 3723 {
		t.Fatalf("a phone file has no address: %+v", onPhone)
	}
	if len(b.Playlists) != 1 || len(b.Playlists[0].Songs) != 2 || len(b.Artists) != 1 || len(b.Albums) != 1 {
		t.Fatalf("got %+v", b)
	}
	// Two recorded listens of Harbour, and Tide's last play.
	if len(b.Plays) != 3 || b.Plays[0].Seconds != 60 || !b.Plays[2].At.Equal(time.UnixMilli(3000)) {
		t.Fatalf("plays: %+v", b.Plays)
	}
	for name, content := range map[string]string{"a PC backup": `{"version":1,"tracks":[]}`, "noise": "hello", "newer": `{"schemaVersion":9,"likedSongs":[],"playlists":[]}`} {
		os.WriteFile(file, []byte(content), 0o600)
		_, err := ReadPhoneBackup(file)
		if err == nil || name != "newer" && !errors.Is(err, ErrNotPhoneBackup) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
