package signin

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type memory map[string][]byte

func (m memory) Get(name string) ([]byte, error) {
	v, ok := m[name]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return v, nil
}
func (m memory) Set(name string, v []byte) error { m[name] = v; return nil }
func (m memory) Delete(name string) error        { delete(m, name); return nil }

func TestTheSessionIsNeverWrittenReadably(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "account"), Keys: memory{}, Name: "k"}
	if _, err := s.Load(); !errors.Is(err, ErrNone) {
		t.Fatalf("got %v", err)
	}
	const value = "SAPISID=very-secret; other=1"
	if err := s.Save(value); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.Path)
	if err != nil || bytes.Contains(data, []byte("very-secret")) || bytes.Contains(data, []byte("SAPISID")) {
		t.Fatalf("the file shows the cookie: %v", err)
	}
	if got, err := s.Load(); err != nil || got != value {
		t.Fatalf("got %q, %v", got, err)
	}
	data[len(data)-1] ^= 1
	os.WriteFile(s.Path, data, 0o600)
	if _, err := s.Load(); err == nil {
		t.Fatal("a changed file must not open")
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !errors.Is(err, ErrNone) || len(s.Keys.(memory)) != 0 {
		t.Fatalf("after signing out: %v", err)
	}
}

func TestOnlyYouTubeCookiesAreTaken(t *testing.T) {
	now := time.Now()
	header, ok := session([]cookie{
		{Name: "SAPISID", Value: "abc", Domain: ".youtube.com"},
		{Name: "SID", Value: "google-only", Domain: ".google.com"},
		{Name: "OLD", Value: "gone", Domain: ".youtube.com", Expires: float64(now.Add(-time.Hour).Unix())},
		{Name: "PREF", Value: "x", Domain: "music.youtube.com"},
		{Name: "EVIL", Value: "a\r\nHost: b", Domain: ".youtube.com"},
		{Name: "FAKE", Value: "y", Domain: ".notyoutube.com"},
	}, now)
	if !ok || header != "SAPISID=abc; PREF=x" {
		t.Fatalf("got %q, %v", header, ok)
	}
	if _, ok := session([]cookie{{Name: "SAPISID", Value: "abc", Domain: ".google.com"}}, now); ok {
		t.Fatal("a Google cookie alone is not a YouTube session")
	}
}

// Runs a real browser with no account. It checks that the window the user
// gets is an ordinary one, that closing it ends the wait, and that a session
// left in the profile is read and the profile deleted. It shows a small window
// for a moment. Set MUSEFLOW_BROWSER_TEST=1 to run it.
func TestARealBrowserWindowAndItsSession(t *testing.T) {
	if os.Getenv("MUSEFLOW_BROWSER_TEST") == "" {
		t.Skip("set MUSEFLOW_BROWSER_TEST=1 to start a browser")
	}
	browser, ok := FindBrowser()
	if !ok {
		t.Skip("no browser")
	}
	seen := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/seen" {
			select {
			case seen <- r.URL.RawQuery:
			default:
			}
			return
		}
		w.Write([]byte(`<script>fetch('/seen?webdriver='+navigator.webdriver)</script>`))
	}))
	defer server.Close()

	// Nobody signs in: the window is closed, as its close button would.
	profile, err := os.MkdirTemp("", profilePrefix)
	if err != nil {
		t.Fatal(err)
	}
	defer remove(profile)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	go func() {
		select {
		case got := <-seen:
			if got != "webdriver=false" {
				t.Errorf("the page saw %s", got)
			}
		case <-ctx.Done():
			return
		}
		time.Sleep(time.Second)
		closeWindows(profile)
	}()
	if err := show(ctx, Options{Browser: browser, URL: server.URL}, profile); err != nil {
		t.Fatalf("show: %v", err)
	}
	if _, err := read(ctx, browser, profile); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("read of an empty profile: %v", err)
	}

	// Once the title says YouTube Music, the window closes without being asked.
	done := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<title>YouTube Music</title>signed in`))
	}))
	defer done.Close()
	quick, stopQuick := context.WithTimeout(context.Background(), 30*time.Second)
	defer stopQuick()
	start := time.Now()
	if err := show(quick, Options{Browser: browser, URL: done.URL, Done: "YouTube Music"}, profile); err != nil {
		t.Fatalf("the window did not close itself: %v", err)
	}
	t.Logf("closed itself after %v", time.Since(start).Round(time.Second))

	// A lasting session cookie left in the profile is found again.
	stop := startBrowser(t, browser, profile)
	tools, err := connect(ctx, profile, make(chan struct{}))
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]any{"cookies": []map[string]any{{"name": "SAPISID", "value": "made-up", "domain": ".youtube.com",
		"path": "/", "secure": true, "expires": time.Now().Add(time.Hour).Unix()}}}
	if err := tools.call("Storage.setCookies", set, nil); err != nil {
		t.Fatal(err)
	}
	tools.shut()
	stop()
	header, err := read(ctx, browser, profile)
	if err != nil || header != "SAPISID=made-up" {
		t.Fatalf("read back %q, %v", header, err)
	}
	if err := remove(profile); err != nil {
		t.Fatalf("the profile stayed: %v", err)
	}
}
