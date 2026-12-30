package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/discord"
	"museflow/internal/library"
	"museflow/internal/ytm"
)

func change(a *App, fn func(*library.Settings)) {
	s := a.lib.Settings()
	fn(&s)
	a.lib.SetSettings(s)
}

func TestDislikedSongsArePassedOver(t *testing.T) {
	a, _ := fixtureApp(t, "")
	change(a, func(s *library.Settings) { s.SkipDisliked = true })
	ids := a.lists.all[:5]
	a.playList(ids, 0)
	a.dislike(a.queue[1])
	a.next(true)
	if a.index != 2 {
		t.Fatalf("at %d, not past the disliked song", a.index)
	}
	a.previous()
	if a.index != 1 {
		t.Fatal("going back did not play it")
	}
	// Disliking the song playing moves on; liking takes the dislike back.
	a.playIndex(3)
	playing := a.current
	a.dislike(playing)
	if a.index != 4 {
		t.Fatalf("at %d after disliking the song playing", a.index)
	}
	if song, _ := a.track(playing); !a.disliked(song) || song.Liked {
		t.Fatal("not disliked")
	}
	a.like(playing)
	if song, _ := a.track(playing); a.disliked(song) {
		t.Fatal("liked and disliked at once")
	}
	change(a, func(s *library.Settings) { s.SkipDisliked = false })
	if a.following(1) != 1 {
		t.Fatal("skipping with the setting off")
	}
}

func TestSongsMarkedAsAIAreSkipped(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	fake.madeByAI = map[string]bool{"a2": true}
	change(a, func(s *library.Settings) { s.SkipAI, s.NoAutoplay = true, true })
	a.playList(a.songIDs([]ytm.Item{song("a1", "One", "X"), song("a2", "Two", "X"), song("a3", "Three", "X")}), 0)
	r.settle()
	a.askNextAI()
	r.settle()
	a.next(true)
	r.settle()
	if now, _ := a.track(a.current); now.Video != "a3" {
		t.Fatalf("playing %s", now.Video)
	}
	// Picked by hand, it is found to be marked and passed over too.
	a.playIndex(1)
	r.settle()
	r.settle()
	if now, _ := a.track(a.current); now.Video != "a3" {
		t.Fatalf("picked: playing %s", now.Video)
	}
}

func TestShortcutsCanBeChanged(t *testing.T) {
	seen := map[string]string{}
	for _, action := range keyActions {
		mods, key, ok := parseKeys(action.usual)
		if !ok || key == 0 && mods == 0 {
			t.Fatalf("%s: %q cannot be read", action.id, action.usual)
		}
		if other := seen[action.usual]; other != "" {
			t.Fatalf("%s and %s share %s", action.id, other, action.usual)
		}
		seen[action.usual] = action.id
	}
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 1280, 1400)
	click(t, tt, "Settings")
	a.settingsTab = "Shortcuts"
	tt.Frame()
	click(t, tt, "Change the keys for Mute")
	tt.Key(ui.Cmd, ui.KeyU)
	tt.Frame()
	if a.rebinding != "" || a.lib.Settings().Keys["mute"] != "Ctrl+U" {
		t.Fatalf("got %v, waiting for %q", a.lib.Settings().Keys, a.rebinding)
	}
	tt.Key(ui.Cmd, ui.KeyU)
	tt.Frame()
	if !a.muted {
		t.Fatal("the new keys do nothing")
	}
	// Keys given to another action leave the first without any.
	click(t, tt, "Change the keys for Shuffle")
	tt.Key(ui.Cmd, ui.KeyU)
	tt.Frame()
	if keys := a.lib.Settings().Keys; keys["shuffle"] != "Ctrl+U" || keys["mute"] != "" {
		t.Fatal(keys)
	}
	// A plain letter is refused, and Esc leaves things as they were.
	click(t, tt, "Change the keys for Repeat")
	tt.Key(0, ui.KeyQ)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, changed := a.lib.Settings().Keys["repeat"]; changed || a.rebinding != "" {
		t.Fatal("repeat was changed")
	}
	click(t, tt, "Reset all")
	if len(a.lib.Settings().Keys) != 0 {
		t.Fatal("not reset")
	}
}

func TestTheSystemThemeFollowsWindows(t *testing.T) {
	a, _ := fixtureApp(t, "")
	change(a, func(s *library.Settings) { s.Look.System, s.Light = true, false })
	for _, dark := range []bool{true, false} {
		a.systemDark = dark
		if a.isDark() != dark {
			t.Fatalf("Windows dark %v, the app %v", dark, a.isDark())
		}
		if s, _ := a.themeFor(a.isDark()); s.Dark != dark {
			t.Fatal("the colours did not follow")
		}
	}
}

func TestPlaysAreScrobbled(t *testing.T) {
	var sent []string
	var down bool
	arrived := make(chan struct{}, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if down {
			http.Error(w, "down", http.StatusBadGateway)
		} else {
			sent = append(sent, r.PostForm.Get("method")+" "+r.PostForm.Get("track[0]")+r.PostForm.Get("track"))
			_, _ = w.Write([]byte(`{}`))
		}
		arrived <- struct{}{}
	}))
	defer server.Close()
	a, player := fixtureApp(t, "")
	queue := filepath.Join(t.TempDir(), "queue.json")
	a.openScrobbling(&pocket{`{"Key":"k","Secret":"s","Session":"x","Name":"me"}`}, queue)
	a.lastfm.root = server.URL
	a.playList(a.lists.all, 0)
	first, _ := a.track(a.current)
	a.scrobble()
	<-arrived // now playing
	// Skipping about in the song is not listening to it.
	player.at = time.Duration(first.Seconds*0.9) * time.Second
	a.scrobble()
	if len(a.lastfm.waiting) != 0 {
		t.Fatal("counted a song that was not heard")
	}
	down = true
	a.lastfm.heard = time.Duration(first.Seconds/2) * time.Second
	a.scrobble()
	a.scrobble()
	<-arrived
	a.work.Wait()
	if kept, err := os.ReadFile(queue); err != nil || !strings.Contains(string(kept), first.Title) || len(a.lastfm.waiting) != 1 {
		t.Fatalf("not kept for later: %s %v", kept, err)
	}
	down = false
	a.lastfm.retryAt = time.Time{}
	a.scrobble()
	<-arrived
	a.work.Wait()
	if len(a.lastfm.waiting) != 0 || len(sent) != 2 || sent[1] != "track.scrobble "+first.Title {
		t.Fatalf("waiting %d, sent %q", len(a.lastfm.waiting), sent)
	}
}

type statusRecorder struct {
	shown  []discord.Activity
	closed bool
}

func (s *statusRecorder) Set(a discord.Activity) { s.shown = append(s.shown, a) }
func (s *statusRecorder) Close()                 { s.closed = true }

func TestTheDiscordStatusFollowsTheSong(t *testing.T) {
	a, player := fixtureApp(t, "")
	recorder := &statusRecorder{}
	a.discord.open = func(string) presence { return recorder }
	a.playList(a.lists.all, 0)
	a.syncDiscord()
	if len(recorder.shown) != 0 {
		t.Fatal("shown while off")
	}
	change(a, func(s *library.Settings) { s.Discord, s.DiscordID = true, "123456789012345678" })
	a.syncDiscord()
	a.syncDiscord()
	now, _ := a.track(a.current)
	if len(recorder.shown) != 1 || recorder.shown[0].Title != now.Title || !recorder.shown[0].End.After(recorder.shown[0].Start) {
		t.Fatalf("%+v", recorder.shown)
	}
	player.paused = true
	a.syncDiscord()
	if len(recorder.shown) != 2 || recorder.shown[1] != (discord.Activity{}) {
		t.Fatal("not cleared on pause")
	}
	change(a, func(s *library.Settings) { s.Discord = false })
	a.syncDiscord()
	if !recorder.closed {
		t.Fatal("left open")
	}
}

func TestAnAssistantCanWorkTheQueue(t *testing.T) {
	r, player, _ := onlineRig(t)
	a := r.a
	// The rig holds updates until it settles; here they run at once.
	a.onMain = func(fn func()) { fn() }
	ctx := context.Background()
	ask := func(name, args string) (string, error) {
		t.Helper()
		out, err := a.mcpCall(ctx, name, json.RawMessage(args))
		data, _ := json.Marshal(out)
		return string(data), err
	}
	found, err := ask("search", `{"query":"velvet"}`)
	if err != nil || !strings.Contains(found, "Velvet Hours") || !strings.Contains(found, "Glass Harbour") {
		t.Fatal(found, err)
	}
	if _, err := ask("search", `{"query":"tide"}`); err == nil {
		t.Fatal("searches are not spaced")
	}
	ids := a.lists.all
	if _, err := ask("play_now", `{"id":`+itoa(ids[0])+`}`); err != nil || a.current != ids[0] || !player.Playing() {
		t.Fatal(a.current, err)
	}
	if _, err := ask("queue_add", `{"ids":[`+itoa(ids[2])+`,`+itoa(ids[3])+`],"position":"next"}`); err != nil {
		t.Fatal(err)
	}
	if a.queue[a.index+1] != ids[2] || a.queue[a.index+2] != ids[3] {
		t.Fatal("not next, in order:", a.queue)
	}
	length := len(a.queue)
	if _, err := ask("queue_remove", `{"index":1}`); err != nil || len(a.queue) != length-1 {
		t.Fatal(len(a.queue), err)
	}
	if _, err := ask("queue_clear", `{}`); err == nil {
		t.Fatal("cleared without being sure")
	}
	if _, err := ask("queue_clear", `{"confirm":true}`); err != nil || len(a.queue) != 1 {
		t.Fatal(a.queue, err)
	}
	state, err := ask("set_volume", `{"volume":30}`)
	if err != nil || !strings.Contains(state, `"volume":30`) {
		t.Fatal(state, err)
	}
	if _, err := ask("set_repeat", `{"mode":"song"}`); err != nil || a.repeat != repeatOne {
		t.Fatal(err)
	}
	if _, err := ask("play_now", `{"id":999999}`); err == nil {
		t.Fatal("played a song that is not there")
	}
	if _, err := ask("playback", `{"action":"pause"}`); err != nil || player.Playing() {
		t.Fatal(err)
	}
}

func TestNewSongsAreAnnouncedWhileElsewhere(t *testing.T) {
	a, _ := fixtureApp(t, "")
	var told []string
	front := false
	a.desktop.notify = func(title, _ string, _ []byte) { told = append(told, title) }
	a.desktop.focused = func() bool { return front }
	a.playList(a.lists.all, 0)
	change(a, func(s *library.Settings) { s.Notify = true })
	a.next(false)
	front = true
	a.next(false)
	if now, _ := a.track(a.queue[1]); len(told) != 1 || told[0] != now.Title {
		t.Fatal(told)
	}
}

// Every settings page draws, at the smallest window, with everything set up.
func TestEverySettingsPageDraws(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.control.path = filepath.Join(t.TempDir(), "mcp.sock")
	a.account.window = func(context.Context) (string, error) { return "", nil }
	a.ffmpeg = ""
	a.openScrobbling(&pocket{}, filepath.Join(t.TempDir(), "q.json"))
	a.discord.open = func(string) presence { return &statusRecorder{} }
	change(a, func(s *library.Settings) { s.Control = true })
	a.playList(a.lists.all, 0)
	tt := ui.NewTester(a.view, 940, 600)
	a.navigate(pageSettings)
	for _, tab := range a.settingsTabs(nil, a.darkScheme()) {
		a.settingsTab = tab.name
		tt.Frame()
		if a.fault != nil {
			t.Fatalf("%s broke the screen", tab.name)
		}
	}
}

// shut is a vault that keeps nothing, as where there is no keyring.
type shut struct{ pocket }

func (*shut) Save(string) error { return errors.New("secret service: no such collection") }

func TestAKeyThatCannotBeKeptIsNotCalledSaved(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.openScrobbling(&shut{}, filepath.Join(t.TempDir(), "q.json"))
	a.lastfm.draftKey, a.lastfm.draftSecret = "k", "s"
	a.saveLastfmKey()
	if a.lastfm.account.Key != "" {
		t.Fatal("called saved")
	}
	if a.lastfm.draftKey != "k" || a.lastfm.draftSecret != "s" || a.message == "" {
		t.Fatal("what was typed was lost, or nothing was said", a.message)
	}
}

func TestAKeyThatIsKeptClearsTheBoxes(t *testing.T) {
	a, _ := fixtureApp(t, "")
	kept := &pocket{}
	a.openScrobbling(kept, filepath.Join(t.TempDir(), "q.json"))
	a.lastfm.draftKey, a.lastfm.draftSecret = " k ", "s"
	a.saveLastfmKey()
	if a.lastfm.account.Key != "k" || a.lastfm.draftKey != "" || a.lastfm.draftSecret != "" || kept.value == "" {
		t.Fatalf("account %+v, kept %q", a.lastfm.account, kept.value)
	}
}
