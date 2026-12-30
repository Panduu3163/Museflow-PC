package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, test := range []struct {
		a, b string
		want bool
	}{
		{"0.2.0", "0.1.0", true},
		{"0.1.10", "0.1.9", true},
		{"1.0", "0.9.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.2.0", false},
		{"1.0.0", "1.0.0-beta", true},
		{"1.0.0-beta", "1.0.0", false},
		{"two", "1.0.0", false},
		{"1.0.0", "", false},
	} {
		if got := Newer(test.a, test.b); got != test.want {
			t.Errorf("Newer(%q, %q) = %v", test.a, test.b, got)
		}
	}
}

// server stands for GitHub: the list, the web feed and one setup program.
func server(t *testing.T, list func(base string) string, apiStatus int) (Source, *httptest.Server) {
	t.Helper()
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			w.WriteHeader(apiStatus)
			fmt.Fprint(w, list(s.URL))
		case "/feed":
			fmt.Fprintf(w, `<feed xmlns="http://www.w3.org/2005/Atom">
				<entry><link rel="alternate" href="%[1]s/releases/tag/v9.0.0"/></entry>
				<entry><link rel="alternate" href="%[1]s/releases/tag/pc-v0.4.0"/></entry>
				<entry><link rel="alternate" href="%[1]s/releases/tag/pc-v0.5.0-beta"/></entry>
			</feed>`, s.URL)
		default:
			fmt.Fprint(w, "setup program")
		}
	}))
	t.Cleanup(s.Close)
	return Source{API: s.URL + "/api", Feed: s.URL + "/feed", Repo: s.URL}, s
}

func releases(base string) string {
	sum := sha256.Sum256([]byte("setup program"))
	asset := func(version string) string {
		return fmt.Sprintf(`{"name":"museflow-setup-%s-amd64.exe","browser_download_url":"%s/releases/download/pc-v%[1]s/museflow-setup-%[1]s-amd64.exe","size":13,"digest":"sha256:%[3]s"}`,
			version, base, hex.EncodeToString(sum[:]))
	}
	return `[
		{"tag_name":"v2.1.0","assets":[]},
		{"tag_name":"pc-v0.9.0","prerelease":true,"assets":[]},
		{"tag_name":"pc-v0.8.0","draft":true,"assets":[]},
		{"tag_name":"pc-v0.2.0","body":"Older","assets":[` + asset("0.2.0") + `]},
		{"tag_name":"pc-v0.3.0","body":"Newest","assets":[` + asset("0.3.0") + `]}
	]`
}

func TestLatestTakesTheNewestPCRelease(t *testing.T) {
	source, s := server(t, releases, http.StatusOK)
	got, err := source.Latest(context.Background(), s.Client())
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "0.3.0" || got.Notes != "Newest" || got.Size != 13 || got.URL == "" {
		t.Fatalf("got %+v", got)
	}
	path, err := Download(context.Background(), s.Client(), got, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "setup program" {
		t.Fatalf("downloaded %q", data)
	}
}

func TestADifferentFileIsThrownAway(t *testing.T) {
	source, s := server(t, releases, http.StatusOK)
	got, err := source.Latest(context.Background(), s.Client())
	if err != nil {
		t.Fatal(err)
	}
	got.SHA256 = strings.Repeat("0", 64)
	folder := t.TempDir()
	if _, err := Download(context.Background(), s.Client(), got, folder, nil); err == nil {
		t.Fatal("a file with another checksum was kept")
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Fatalf("left %v behind", left)
	}
}

func TestAnAddressElsewhereIsNotFetched(t *testing.T) {
	source, s := server(t, func(string) string { return releases("https://example.com") }, http.StatusOK)
	got, err := source.Latest(context.Background(), s.Client())
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "" || got.Page == "" {
		t.Fatalf("got %+v", got)
	}
}

func TestNoPCReleaseYet(t *testing.T) {
	source, s := server(t, func(string) string { return `[{"tag_name":"v2.1.0"}]` }, http.StatusOK)
	if _, err := source.Latest(context.Background(), s.Client()); !errors.Is(err, ErrNone) {
		t.Fatalf("got %v", err)
	}
}

// When the API turns the request away, the web feed still says what is newest.
func TestTheFeedStandsInForTheAPI(t *testing.T) {
	source, s := server(t, releases, http.StatusForbidden)
	got, err := source.Latest(context.Background(), s.Client())
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "0.4.0" || got.URL != "" || got.Page != s.URL+"/releases/tag/pc-v0.4.0" {
		t.Fatalf("got %+v", got)
	}
}
