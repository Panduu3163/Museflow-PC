package artwork

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type served func(*http.Request) (*http.Response, error)

func (s served) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }

func TestPicturesAreOnDiskBeforeTheyAreShown(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	asked := 0
	was := web.Transport
	web.Transport = served(func(*http.Request) (*http.Response, error) {
		mu.Lock()
		asked++
		mu.Unlock()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(picture.Bytes()))}, nil
	})
	t.Cleanup(func() { web.Transport = was })
	dir := t.TempDir()
	c := New(dir, "", 1<<20, nil)
	defer c.Close()
	const address = "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"
	c.Warm(address, "https://example.com/no.jpg", address)
	on := filepath.Join(dir, coverName(address, 0)+".jpg")
	for range 100 {
		if _, err := os.Stat(on); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(on); err != nil || c.Loads() != 0 {
		t.Fatal("not downloaded, or decoded before it was asked for", err)
	}
	// Shown, it needs no second download.
	for range 100 {
		if c.Get(address, 0, 128) != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if c.Ready(address, 0, 128) == nil || asked != 1 {
		t.Fatalf("shown after %d downloads", asked)
	}
}
