// Package selfupdate finds a newer MuseFlow for PC and fetches its setup
// program, as the Android app does with its APK: from the releases of the
// MuseFlow PC repository on GitHub. The PC app's releases are tagged
// "pc-v1.2.3", and a setup program is only run when it is the very file GitHub
// describes.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// TagPrefix starts the tag of every release of the PC app.
const TagPrefix = "pc-v"

// Source says where releases are listed and which addresses may be fetched.
type Source struct {
	API  string // the list of releases, as GitHub's API describes it
	Feed string // the same as a web feed, which has no limit on how often
	Repo string // the repository's web address
	// Asset names this system's package of a version; nil is the setup program
	// of Windows. A release without one is not a newer version for this system.
	Asset func(version string) string
}

// MuseFlow is the PC app's repository. Repo must be spelled as GitHub spells
// it: a download is taken only from an address that starts with it.
var MuseFlow = Source{
	API:  "https://api.github.com/repos/Panduu3163/Museflow-PC/releases?per_page=100",
	Feed: "https://github.com/Panduu3163/Museflow-PC/releases.atom",
	Repo: "https://github.com/Panduu3163/Museflow-PC",
}

// No setup program is near this large.
const largest = 1 << 30

// Release is one version of the PC app.
type Release struct {
	Version string
	Notes   string
	// Page is the release on GitHub.
	Page string
	// URL, Size and SHA256 describe the setup program; URL is empty when it
	// cannot be checked, and the release can then only be opened on GitHub.
	URL    string
	Size   int64
	SHA256 string
}

// ErrNone says no release of the PC app has been published.
var ErrNone = errors.New("no release of MuseFlow for PC is published yet")

// Latest asks for the newest release. Nothing about this PC or its user is
// sent beyond what any request carries.
func (s Source) Latest(ctx context.Context, client *http.Client) (Release, error) {
	found, err := s.fromAPI(ctx, client)
	if err == nil || errors.Is(err, ErrNone) {
		return found, err
	}
	// The feed does not say which packages a release has.
	if s.Asset != nil {
		return Release{}, err
	}
	// GitHub's API answers only 60 times an hour for one internet address,
	// which many computers can share.
	if fallback, feedErr := s.fromFeed(ctx, client); feedErr == nil {
		return fallback, nil
	}
	return Release{}, err
}

func get(ctx context.Context, client *http.Client, address, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MuseFlow-PC")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("GitHub could not be reached")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			return nil, errors.New("GitHub is taking no more requests from this network for now; try again in an hour")
		}
		return nil, fmt.Errorf("GitHub answered HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// asset is a file of a release.
type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

func (s Source) fromAPI(ctx context.Context, client *http.Client) (Release, error) {
	resp, err := get(ctx, client, s.API, "application/vnd.github+json")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	var list []struct {
		Tag        string  `json:"tag_name"`
		Draft      bool    `json:"draft"`
		Prerelease bool    `json:"prerelease"`
		Body       string  `json:"body"`
		Assets     []asset `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&list); err != nil {
		return Release{}, errors.New("the list of releases could not be read")
	}
	best := Release{}
	for _, r := range list {
		version, ok := versionOf(r.Tag)
		if !ok || r.Draft || r.Prerelease || best.Version != "" && !Newer(version, best.Version) {
			continue
		}
		name := assetName(version)
		if s.Asset != nil {
			name = s.Asset(version)
			if !slices.ContainsFunc(r.Assets, func(a asset) bool { return a.Name == name }) {
				continue
			}
		}
		best = Release{Version: version, Notes: strings.TrimSpace(r.Body), Page: s.page(r.Tag)}
		for _, a := range r.Assets {
			sum, ok := strings.CutPrefix(a.Digest, "sha256:")
			if a.Name != name || !ok || len(sum) != 64 ||
				!strings.HasPrefix(a.URL, s.Repo+"/releases/download/") || a.Size <= 0 || a.Size > largest {
				continue
			}
			best.URL, best.Size, best.SHA256 = a.URL, a.Size, strings.ToLower(sum)
		}
	}
	if best.Version == "" {
		return Release{}, ErrNone
	}
	return best, nil
}

// fromFeed reads the newest tag from the web feed, which gives no checksum:
// the release is then only offered to be opened.
func (s Source) fromFeed(ctx context.Context, client *http.Client) (Release, error) {
	resp, err := get(ctx, client, s.Feed, "")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	var feed struct {
		Entries []struct {
			Link struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&feed); err != nil {
		return Release{}, errors.New("the list of releases could not be read")
	}
	best := Release{}
	for _, e := range feed.Entries {
		_, tag, ok := strings.Cut(e.Link.Href, "/releases/tag/")
		if !ok {
			continue
		}
		tag, err := url.PathUnescape(tag)
		if err != nil {
			continue
		}
		version, ok := versionOf(tag)
		// The feed does not mark prereleases; their versions say so.
		if !ok || strings.Contains(version, "-") || best.Version != "" && !Newer(version, best.Version) {
			continue
		}
		best = Release{Version: version, Page: s.page(tag)}
	}
	// The feed holds only the newest few releases, so finding none of the PC
	// app's there does not say there are none.
	if best.Version == "" {
		return Release{}, ErrNone
	}
	return best, nil
}

func (s Source) page(tag string) string { return s.Repo + "/releases/tag/" + url.PathEscape(tag) }

// assetName is the setup program's name, as the build writes it.
func assetName(version string) string { return "museflow-setup-" + version + "-amd64.exe" }

// versionOf is the version a tag of the PC app names.
func versionOf(tag string) (string, bool) {
	version, ok := strings.CutPrefix(tag, TagPrefix)
	if !ok || strings.ContainsAny(version, `/\ `) {
		return "", false
	}
	_, _, ok = parse(version)
	return version, ok
}

// parse splits "1.2.3-beta.1" into its numbers and what follows the dash.
func parse(version string) (numbers []int, suffix string, ok bool) {
	core, suffix, _ := strings.Cut(version, "-")
	for _, part := range strings.Split(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, "", false
		}
		numbers = append(numbers, n)
	}
	return numbers, suffix, true
}

// Newer says a is a later version than b. A version with something after a
// dash comes before the same one without. Versions that cannot be read are
// never called newer.
func Newer(a, b string) bool {
	x, xs, okX := parse(a)
	y, ys, okY := parse(b)
	if !okX || !okY {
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
	if (xs == "") != (ys == "") {
		return xs == ""
	}
	return xs > ys
}

// Download fetches the setup program of r into folder and returns its path,
// only when it is exactly the file the release describes. progress, when not
// nil, is told how much has arrived.
func Download(ctx context.Context, client *http.Client, r Release, folder string, progress func(done, total int64)) (string, error) {
	if r.URL == "" || len(r.SHA256) != 64 {
		return "", errors.New("this release cannot be checked; open it on GitHub instead")
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	resp, err := get(ctx, client, r.URL, "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	path := filepath.Join(folder, assetName(r.Version))
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return "", err
	}
	defer os.Remove(part) // gone already when all goes well
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), &counted{r: io.LimitReader(resp.Body, r.Size+1), total: r.Size, tell: progress})
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errors.New("the download was interrupted")
	}
	if n != r.Size || hex.EncodeToString(sum.Sum(nil)) != r.SHA256 {
		return "", errors.New("the download is not the file the release describes, so it was thrown away")
	}
	os.Remove(path)
	if err := os.Rename(part, path); err != nil {
		return "", err
	}
	return path, nil
}

// counted tells how far a download is.
type counted struct {
	r     io.Reader
	done  int64
	total int64
	tell  func(done, total int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.done += int64(n)
	if c.tell != nil && n > 0 {
		c.tell(c.done, c.total)
	}
	return n, err
}
