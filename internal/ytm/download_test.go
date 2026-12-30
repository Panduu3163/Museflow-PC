package ytm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestARefusedDownloadGetsANewAddress(t *testing.T) {
	const song = "\x1a\x45\xdf\xa3 the whole song"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/refused" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(song))
	}))
	defer server.Close()
	c, asked := New(), 0
	c.renew = func(context.Context, string) (Stream, error) {
		asked++
		return Stream{URL: server.URL + "/fine"}, nil
	}
	dir := t.TempDir()
	file, err := c.Download(context.Background(), Stream{URL: server.URL + "/refused"}, dir, "abc", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if string(got) != song || filepath.Ext(file) != ".webm" || asked != 1 {
		t.Fatalf("got %q as %s after %d new addresses", got, file, asked)
	}

	c.renew = func(context.Context, string) (Stream, error) { return Stream{URL: server.URL + "/refused"}, nil }
	if _, err := c.Download(context.Background(), Stream{URL: server.URL + "/refused"}, t.TempDir(), "abc", nil); err == nil {
		t.Fatal("it must give up in the end")
	}
}
