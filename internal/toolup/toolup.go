// Package toolup keeps the copy of yt-dlp beside the app current. A new one is
// installed only from the project's own releases, and only if it is the very
// file the release says it is.
package toolup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"museflow/internal/proc"
)

// Source says where releases are listed and which addresses may be fetched.
type Source struct {
	API    string // the newest release, as GitHub's API describes it
	Prefix string // every download begins with this
}

// YtDlp is the project's own releases.
var YtDlp = Source{
	API:    "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest",
	Prefix: "https://github.com/yt-dlp/yt-dlp/releases/download/",
}

// asset is the file of a release for this system.
var asset = assetFor(runtime.GOOS, runtime.GOARCH)

func assetFor(system, arch string) string {
	switch {
	case system == "windows":
		return "yt-dlp.exe"
	case arch == "arm64":
		return "yt-dlp_linux_aarch64"
	}
	return "yt-dlp_linux"
}

// No release is near this large.
const largest = 200 << 20

// Release is one version and the file of it.
type Release struct {
	Version string
	URL     string
	Size    int64
	SHA256  string
}

// Latest asks for the newest release. Nothing about this PC or its user is
// sent beyond what any request carries.
func (s Source) Latest(ctx context.Context, client *http.Client) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.API, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "MuseFlow-PC")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, errors.New("GitHub could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub answered HTTP %d", resp.StatusCode)
	}
	var found struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&found); err != nil {
		return Release{}, errors.New("the list of releases could not be read")
	}
	for _, a := range found.Assets {
		if a.Name != asset {
			continue
		}
		sum, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok || len(sum) != 64 || !strings.HasPrefix(a.URL, s.Prefix) || a.Size <= 0 || a.Size > largest {
			return Release{}, errors.New("the newest release cannot be checked, so it is not used")
		}
		return Release{Version: found.Tag, URL: a.URL, Size: a.Size, SHA256: strings.ToLower(sum)}, nil
	}
	return Release{}, errors.New("the newest release has no file for this PC")
}

// Installed is the version of the program at path.
func Installed(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := proc.Command(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("asking for the version: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// numbers splits a version such as 2026.12.12 into its parts.
func numbers(version string) []int {
	var out []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// Newer says a is a later version than b. Versions that cannot be read are
// never called newer.
func Newer(a, b string) bool {
	x, y := numbers(a), numbers(b)
	if x == nil || y == nil {
		return false
	}
	for i := 0; i < max(len(x), len(y)); i++ {
		var m, n int
		if i < len(x) {
			m = x[i]
		}
		if i < len(y) {
			n = y[i]
		}
		if m != n {
			return m > n
		}
	}
	return false
}

// Age is how old a version dated as yt-dlp dates them is, or zero.
func Age(version string, now time.Time) time.Duration {
	n := numbers(version)
	if len(n) < 3 || n[0] < 2000 {
		return 0
	}
	return now.Sub(time.Date(n[0], time.Month(n[1]), n[2], 0, 0, 0, 0, time.UTC))
}

// Install fetches the release and puts it at path. What is there stays unless
// the new file is exactly the one described.
func Install(ctx context.Context, client *http.Client, release Release, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, release.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MuseFlow-PC")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("the download could not be started")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the download answered HTTP %d", resp.StatusCode)
	}
	part := path + ".new"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	defer os.Remove(part) // gone already when all goes well
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(resp.Body, release.Size+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.New("the download was interrupted")
	}
	if n != release.Size || hex.EncodeToString(sum.Sum(nil)) != release.SHA256 {
		return errors.New("the download is not the file the release describes, so it was thrown away")
	}
	// Windows will not replace a program that is running, so the old one is
	// moved aside first and put back if the new one cannot take its place.
	old := path + ".old"
	os.Remove(old)
	moved := os.Rename(path, old) == nil
	if err := os.Rename(part, path); err != nil {
		if moved {
			_ = os.Rename(old, path)
		}
		return err
	}
	os.Remove(old)
	return nil
}
