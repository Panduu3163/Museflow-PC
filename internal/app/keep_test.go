package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"museflow/internal/ytm"
)

func TestAPlayedSongIsKeptAndPlayedFromThePC(t *testing.T) {
	r, player, fake := onlineRig(t)
	a := r.a
	a.openCache(filepath.Join(t.TempDir(), "songs"))
	a.words = nil
	online := a.songIDs(radioSongs)
	online = append(online, a.songID(song("aaaaaaaaaaa", "Kept", "Singer")))
	id := online[len(online)-1]
	a.playFrom([]int{id}, id)
	r.settle()
	// Not after a moment's listening.
	a.tick()
	r.settle()
	if a.kept.Has("aaaaaaaaaaa") {
		t.Fatal("kept too soon")
	}
	player.at = 2 * time.Minute
	a.tick()
	r.settle()
	file, ok := a.kept.Find("aaaaaaaaaaa")
	if !ok {
		t.Fatal("not kept")
	}
	// The next time it comes from the PC, with no address asked for.
	a.streams = map[string]ytm.Stream{}
	asked := len(fake.streams)
	track, _ := a.track(a.current)
	a.playAt(a.index, 0)
	r.settle()
	if player.path != file || len(fake.streams) != asked {
		t.Fatal("asked again for a song that is kept", player.path, track.Title)
	}
	// Without the internet it still plays.
	st := a.lib.Settings()
	st.Offline = true
	a.lib.SetSettings(st)
	if source, ready := a.source(track); !ready || source != file {
		t.Fatal("not playable offline", source)
	}
	// Switched off, it is not used.
	a.kept.SetLimit(0)
	if _, ok := a.kept.Find("aaaaaaaaaaa"); ok {
		t.Fatal("off keeps nothing")
	}
}

func TestWhereKeptSongsGo(t *testing.T) {
	beside, data := t.TempDir(), t.TempDir()
	if got := songFolder("", beside, data); got != filepath.Join(data, "songs") {
		t.Error(got)
	}
	named := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(filepath.Join(beside, "song-folder.txt"), []byte("\ufeff"+named+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := songFolder("", beside, data); got != named {
		t.Error(got)
	}
	if got := songFolder(data, beside, data); got != data {
		t.Error("the chosen folder comes first", got)
	}
	if got := songFolder("", "", data); got != filepath.Join(data, "songs") {
		t.Error("a copy with its own data folder keeps its songs there", got)
	}
}
