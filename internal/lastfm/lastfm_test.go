package lastfm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestRequestsAreSignedAndRefusalsRead(t *testing.T) {
	var got url.Values
	answer := `{"token":"t1"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	c := &Client{Key: "k", Secret: "s", Root: server.URL}
	ctx := context.Background()
	if token, err := c.Token(ctx); err != nil || token != "t1" {
		t.Fatal(token, err)
	}
	// md5 of "api_keykmethodauth.getTokens".
	if got.Get("api_sig") != sign(url.Values{"api_key": {"k"}, "method": {"auth.getToken"}}, "s") || got.Get("format") != "json" {
		t.Fatal(got)
	}
	answer = `{}`
	plays := []Play{{Artist: "A", Title: "T", Seconds: 200, Started: time.Unix(1000, 0)}, {Artist: "B", Title: "U", Started: time.Unix(2000, 0)}}
	if err := c.Scrobble(ctx, "session", plays); err != nil {
		t.Fatal(err)
	}
	if got.Get("artist[0]") != "A" || got.Get("track[1]") != "U" || got.Get("timestamp[1]") != "2000" || got.Get("sk") != "session" {
		t.Fatal(got)
	}
	answer = `{"error":9,"message":"Invalid session key"}`
	err := c.NowPlaying(ctx, "session", plays[0])
	if !SignedOut(err) || Later(err) {
		t.Fatal(err)
	}
	answer = `{"error":16,"message":"Try again"}`
	if err := c.Scrobble(ctx, "session", plays); !Later(err) {
		t.Fatal(err)
	}
	server.Close()
	if err := c.Scrobble(ctx, "session", plays); !Later(err) {
		t.Fatal("no network is not for good:", err)
	}
	if err := c.Scrobble(ctx, "session", nil); err == nil {
		t.Fatal("nothing was sent")
	}
}
