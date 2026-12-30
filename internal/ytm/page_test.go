package ytm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func pages(t *testing.T, answer func(body string) string) *Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		io.WriteString(w, answer(string(body)))
	}))
	t.Cleanup(server.Close)
	c := New()
	c.base, c.trustBase = server.URL, true
	return c
}

// Other playlists like this one follow a playlist's songs on request. They are
// not more songs, and mixed in with them the page lost its song list.
func TestAPlaylistIsNotFollowedIntoOtherPlaylists(t *testing.T) {
	var asked atomic.Int32
	c := pages(t, func(body string) string {
		if strings.Contains(body, "continuation") {
			asked.Add(1)
			return `{}`
		}
		return `{"contents":{"sectionListRenderer":{"contents":[{"musicPlaylistShelfRenderer":{"contents":[` + row("a1") +
			`]}}],"continuations":[{"nextContinuationData":{"continuation":"related"}}]}}}`
	})
	page, err := c.Open(context.Background(), "VLPLsomething")
	if err != nil || len(page.Songs()) != 1 || asked.Load() != 0 {
		t.Fatal(err, len(page.Songs()), asked.Load())
	}
}

// A long playlist's own way on is still taken.
func TestALongPlaylistIsReadToItsEnd(t *testing.T) {
	c := pages(t, func(body string) string {
		if strings.Contains(body, `"page2"`) {
			return `{"onResponseReceivedActions":[` + row("b1") + `]}`
		}
		return `{"contents":[{"musicPlaylistShelfRenderer":{"contents":[` + row("a1") +
			`,{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"page2"}}}}]}}]}`
	})
	page, err := c.Open(context.Background(), "VLPLsomething")
	if err != nil || len(page.Songs()) != 2 {
		t.Fatal(err, len(page.Songs()))
	}
}

func TestAnEmptyPageIsAskedForAgain(t *testing.T) {
	var asked atomic.Int32
	c := pages(t, func(string) string {
		if asked.Add(1) == 1 {
			return `{}`
		}
		return `{"contents":[{"musicShelfRenderer":{"contents":[` + row("a1") + `]}}]}`
	})
	page, err := c.Open(context.Background(), "MPREb_something")
	if err != nil || len(page.Songs()) != 1 {
		t.Fatal(err, len(page.Songs()))
	}
	// Still empty, it is said, after that one more try.
	asked.Store(0)
	c = pages(t, func(string) string { asked.Add(1); return `{}` })
	if _, err := c.Open(context.Background(), "MPREb_something"); err == nil || asked.Load() != 2 {
		t.Fatal(err, asked.Load())
	}
}
