package ytm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func row(id string) string {
	return fmt.Sprintf(`{"musicResponsiveListItemRenderer":{"playlistItemData":{"videoId":%q},"flexColumns":[{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":%q}]}}}]}}`, id, "Song "+id)
}

type seen struct{ path, client, auth, cookie, visitor, body string }

// fake answers as YouTube Music would and remembers how it was asked.
func fake(t *testing.T) (*Client, func() []seen) {
	var mu sync.Mutex
	var log []seen
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var sent struct {
			BrowseID     string `json:"browseId"`
			Continuation string `json:"continuation"`
		}
		json.Unmarshal(body, &sent)
		mu.Lock()
		log = append(log, seen{r.URL.Path, r.Header.Get("X-YouTube-Client-Name"), r.Header.Get("Authorization"), r.Header.Get("Cookie"), r.Header.Get("X-Goog-Visitor-Id"), string(body)})
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "account_menu"):
			if r.Header.Get("Cookie") == "SAPISID=stale" {
				w.Write([]byte(`{"responseContext":{"serviceTrackingParams":[{"params":[{"key":"logged_in","value":"0"}]}]}}`))
				return
			}
			if r.Header.Get("Cookie") == "SAPISID=odd" {
				w.Write([]byte(`{"something":"else"}`))
				return
			}
			w.Write([]byte(`{"x":{"activeAccountHeaderRenderer":{"accountName":{"runs":[{"text":"Test Person"}]},"channelHandle":{"runs":[{"text":"@test"}]}}}}`))
		case strings.HasSuffix(r.URL.Path, "edit_playlist"):
			if strings.Contains(string(body), "theirs") {
				w.Write([]byte(`{"status":"STATUS_FAILED"}`))
				return
			}
			w.Write([]byte(`{"status":"STATUS_SUCCEEDED"}`))
		case strings.HasSuffix(r.URL.Path, "playlist/create"):
			w.Write([]byte(`{"playlistId":"PLmade"}`))
		case sent.Continuation == "page2":
			w.Write([]byte(`{"onResponseReceivedActions":[` + row("b1") + `,` + row("a1") + `]}`))
		case sent.BrowseID == "VLLM":
			w.Write([]byte(`{"contents":[` + row("a1") + `,{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"page2"}}}}]}`))
		default:
			w.Write([]byte(`{"responseContext":{"visitorData":"who-` + r.Header.Get("X-YouTube-Client-Name") + `"}}`))
		}
	}))
	t.Cleanup(server.Close)
	c := New()
	c.base, c.trustBase = server.URL, true
	return c, func() []seen { mu.Lock(); defer mu.Unlock(); return append([]seen(nil), log...) }
}

func TestSignedRequestsCarryTheSessionAndAudioRequestsDoNot(t *testing.T) {
	c, asked := fake(t)
	ctx := context.Background()
	if _, err := c.Account(ctx); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("got %v", err)
	}
	for _, bad := range []string{"nothing", "OTHER=1", "SAPISID=x\r\nHost: y"} {
		if err := c.SetSession(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if err := c.SetSession("SAPISID=secret; PREF=1"); err != nil {
		t.Fatal(err)
	}
	who, err := c.Account(ctx)
	if err != nil || who.Name != "Test Person" || who.Handle != "@test" {
		t.Fatalf("got %+v, %v", who, err)
	}
	liked, err := c.Library(ctx, LikedSongs)
	if err != nil || len(liked) != 2 || liked[1].VideoID != "b1" {
		t.Fatalf("got %+v, %v", liked, err)
	}
	if err := c.Rate(ctx, "a1", true); err != nil {
		t.Fatal(err)
	}
	// The audio of a song is asked for as a stranger would.
	c.Stream(ctx, "a1")
	for _, s := range asked() {
		signed := s.auth != "" || s.cookie != ""
		switch {
		case strings.HasSuffix(s.path, "visitor_id"), strings.HasSuffix(s.path, "player"):
			if signed {
				t.Errorf("%s was sent with the session", s.path)
			}
		default:
			if !strings.HasPrefix(s.auth, "SAPISIDHASH ") || s.cookie != "SAPISID=secret; PREF=1" || s.visitor != "" {
				t.Errorf("%s was not signed properly", s.path)
			}
		}
		if strings.Contains(s.body, "secret") {
			t.Errorf("%s carried the cookie in its body", s.path)
		}
	}
	last := asked()
	if !strings.HasSuffix(last[len(last)-1].path, "player") {
		t.Fatalf("the stream was not asked for: %+v", last)
	}
	if text := fmt.Sprintf("%v %+v", c.session, c.session); strings.Contains(text, "secret") {
		t.Fatal("the session prints its cookie")
	}

	c.SetSession("SAPISID=stale")
	if _, err := c.Account(ctx); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("got %v", err)
	}
	// An answer of an unknown shape is a failure, not a sign-out.
	c.SetSession("SAPISID=odd")
	if _, err := c.Account(ctx); err == nil || errors.Is(err, ErrSignedOut) {
		t.Fatalf("got %v", err)
	}
	c.SetSession("")
	if err := c.Rate(ctx, "a1", true); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("got %v", err)
	}
}

func TestAccountPlaylistsAreEdited(t *testing.T) {
	c, asked := fake(t)
	ctx := context.Background()
	if err := c.AddToPlaylist(ctx, "VLPLmine", "a1"); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("got %v", err)
	}
	c.SetSession("SAPISID=secret")
	if err := c.AddToPlaylist(ctx, "VLPLmine", "a1"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveFromPlaylist(ctx, "VLPLmine", "a1", "entry1"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddToPlaylist(ctx, "VLtheirs", "a1"); err == nil {
		t.Fatal("a refused change must be an error")
	}
	id, err := c.CreatePlaylist(ctx, " Road ", []string{"a1", "not valid"})
	if err != nil || id != "VLPLmade" {
		t.Fatalf("got %q, %v", id, err)
	}
	log := asked()
	if body := log[0].body; !strings.Contains(body, `"playlistId":"PLmine"`) || !strings.Contains(body, `"addedVideoId":"a1"`) {
		t.Fatalf("add sent %s", body)
	}
	if body := log[1].body; !strings.Contains(body, `"setVideoId":"entry1"`) {
		t.Fatalf("remove sent %s", body)
	}
	if body := log[3].body; !strings.Contains(body, `"title":"Road"`) || !strings.Contains(body, `"privacyStatus":"PRIVATE"`) || strings.Contains(body, "not valid") {
		t.Fatalf("create sent %s", body)
	}
	for id, want := range map[string]bool{"VLPLx": true, "VLLM": false, "VLSE": false, "VLRDabc": false, "": false} {
		if Editable(id) != want {
			t.Errorf("Editable(%q) = %v", id, !want)
		}
	}
}

// The session must only ever go to YouTube Music itself.
func TestTheSessionIsNotSentElsewhere(t *testing.T) {
	c, asked := fake(t)
	c.trustBase = false
	c.SetSession("SAPISID=secret")
	c.Account(context.Background())
	for _, s := range asked() {
		if s.cookie != "" || s.auth != "" {
			t.Fatal("the session went to another address")
		}
	}
}
