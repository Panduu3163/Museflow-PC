package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/ytm"
)

func TestPlaybackDetailsSayWhereASongComesFrom(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.words = nil
	id := a.songID(song("aaaaaaaaaaa", "Traced", "Singer"))
	a.playFrom([]int{id}, id)
	r.settle()
	a.traced("aaaaaaaaaaa", ytm.Stream{URL: "https://a.googlevideo.com/x?ip=203.0.113.9", Source: "Direct", Client: "visionOS",
		Format: "audio/webm", Bitrate: 135000, Tries: 3, Took: 1200 * time.Millisecond})
	a.details.open = true
	r.settle()
	for _, want := range []string{"Playback details", "The internet", "Direct", "webm", "135 kbps", "3", "1.2 s"} {
		if !r.tt.HasText(want) {
			t.Error("no", want)
		}
	}
	for _, text := range r.tt.Texts() {
		if len(text) > 8 && text[:8] == "https://" {
			t.Error("the address must not be shown", text)
		}
	}
	click(t, r.tt, "Done")
	r.settle()
	if a.details.open {
		t.Fatal("still open")
	}
}

func TestSettingsChooseTheQuality(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Settings")
	a.settingsTab = "Playback"
	tt.Frame()
	click(t, tt, "Data saver")
	if a.lib.Settings().Quality != "saver" {
		t.Fatal("not chosen")
	}
}
