package toolup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEachSystemTakesItsOwnFile(t *testing.T) {
	for _, c := range [][3]string{
		{"windows", "amd64", "yt-dlp.exe"},
		{"linux", "amd64", "yt-dlp_linux"},
		{"linux", "arm64", "yt-dlp_linux_aarch64"},
	} {
		if got := assetFor(c[0], c[1]); got != c[2] {
			t.Error(c[0], c[1], got)
		}
	}
}

func TestOnlyTheFileTheReleaseDescribesIsInstalled(t *testing.T) {
	const program = "the new program"
	sum := sha256.Sum256([]byte(program))
	digest := "sha256:" + hex.EncodeToString(sum[:])
	served := program
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "2026.12.12", "assets": []any{
				map[string]any{"name": "yt-dlp", "browser_download_url": server.URL + "/dl/other", "size": 1, "digest": digest},
				map[string]any{"name": asset, "browser_download_url": server.URL + "/dl/exe", "size": len(program), "digest": digest},
			}})
			return
		}
		w.Write([]byte(served))
	}))
	defer server.Close()
	source := Source{API: server.URL + "/latest", Prefix: server.URL + "/dl/"}
	release, err := source.Latest(context.Background(), server.Client())
	if err != nil || release.Version != "2026.12.12" || release.Size != int64(len(program)) {
		t.Fatal(release, err)
	}
	path := filepath.Join(t.TempDir(), "yt-dlp.exe")
	if err := os.WriteFile(path, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Another file, of the same length or not, is thrown away.
	for _, wrong := range []string{"the NEW program", program + "!", "short"} {
		served = wrong
		if Install(context.Background(), server.Client(), release, path) == nil {
			t.Fatal("installed", wrong)
		}
		if got, _ := os.ReadFile(path); string(got) != "old" {
			t.Fatal("the old one was lost", string(got))
		}
	}
	served = program
	if err := Install(context.Background(), server.Client(), release, path); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(filepath.Dir(path))
	if got, _ := os.ReadFile(path); string(got) != program || len(left) != 1 {
		t.Fatal(string(got), left)
	}
	// An address outside the project's releases is refused.
	source.Prefix = "https://github.com/yt-dlp/"
	if _, err := source.Latest(context.Background(), server.Client()); err == nil {
		t.Fatal("accepted an address from elsewhere")
	}
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		newer bool
	}{{"2026.12.12", "2026.10.26", true}, {"2026.10.26", "2026.12.12", false}, {"2026.12.12", "2026.12.12", false},
		{"2026.12.12.1", "2026.12.12", true}, {"2027.01.01", "2026.12.31", true}, {"nightly", "2026.01.01", false}} {
		if Newer(c.a, c.b) != c.newer {
			t.Error(c)
		}
	}
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	if days := int(Age("2026.10.26", now).Hours() / 24); days != 64 {
		t.Error(days)
	}
}
