// Package ytm talks to YouTube Music without an account, the way Echo Music
// does: the web player's requests for the catalogue, and the visionOS
// player's for audio addresses that need no script to decode.
package ytm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultBase = "https://music.youtube.com"

	webVersion      = "1.20250219.01.00"
	visionVersion   = "1.02"
	browserAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	visionUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15"

	// Responses larger than this are not catalogue pages.
	responseLimit = 24 << 20
)

// ErrOffline is returned when YouTube Music cannot be reached.
var ErrOffline = errors.New("YouTube Music could not be reached; check the connection")

// ErrRefused is returned when YouTube Music turns this PC away, as it does for
// a while after many searches in a row.
var ErrRefused = errors.New("YouTube Music is turning this PC away for now; try again in a while")

// Client is safe for use from several goroutines.
type Client struct {
	// http fetches audio; api talks to the service and follows no redirects,
	// so that a session cannot be led anywhere else.
	http, api *http.Client
	base      string
	// trustBase lets tests receive the session.
	trustBase bool
	session   *session
	// Ytdlp and Runtime, when set, are tried if the direct audio request
	// fails. Runtime is yt-dlp's --js-runtimes value, such as "deno:C:\…".
	Ytdlp, Runtime string
	// quality is the cap set by SetQuality.
	quality atomic.Int32
	// run runs Ytdlp.
	run func(ctx context.Context, args ...string) ([]byte, error)
	// renew replaces Stream when a download asks for a new address, in tests.
	renew func(ctx context.Context, videoID string) (Stream, error)

	mu      sync.Mutex
	visitor string
	// limited are visitor numbers whose audio addresses were refused; they are
	// not taken up again.
	limited map[string]bool
}

// New makes a client.
func New() *Client {
	c := &Client{
		http: &http.Client{Timeout: 20 * time.Second},
		api: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		base: defaultBase,
	}
	c.run = c.runYtdlp
	return c
}

type device struct {
	name, id, version, agent string
	extra                    map[string]any
	// anonymous requests are never signed, even while signed in.
	anonymous bool
}

var (
	webMusic = device{name: "WEB_REMIX", id: "67", version: webVersion, agent: browserAgent}
	stranger = device{name: "WEB_REMIX", id: "67", version: webVersion, agent: browserAgent, anonymous: true}
	visionOS = device{name: "VISIONOS", id: "101", version: visionVersion, agent: visionUserAgent, anonymous: true, extra: map[string]any{
		"deviceMake": "Apple", "deviceModel": "RealityDevice17,1", "osName": "visionOS",
		"osVersion": "26.5.23O471", "userAgent": visionUserAgent,
	}}
)

func (c *Client) visitorData() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.visitor
}

// newVisitor drops the visitor number, so that the next request is given
// another.
func (c *Client) newVisitor() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.visitor == "" {
		return
	}
	if c.limited == nil {
		c.limited = map[string]bool{}
	}
	c.limited[c.visitor] = true
	c.visitor = ""
}

// post sends one request as the given player and decodes the answer.
func (c *Client) post(ctx context.Context, as device, endpoint string, query url.Values, payload map[string]any) (map[string]any, error) {
	client := map[string]any{"hl": "en", "gl": "US", "clientName": as.name, "clientVersion": as.version}
	for k, v := range as.extra {
		client[k] = v
	}
	c.mu.Lock()
	signed := c.session
	visitor := c.visitor
	c.mu.Unlock()
	// The session goes to YouTube Music and nowhere else.
	if as.anonymous || c.base != defaultBase && !c.trustBase {
		signed = nil
	}
	if signed != nil {
		visitor = "" // the account says who is asking
	}
	if visitor != "" {
		client["visitorData"] = visitor
	}
	if payload == nil {
		payload = map[string]any{}
	}
	payload["context"] = map[string]any{"client": client}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("prettyPrint", "false")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/youtubei/v1/"+endpoint+"?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", as.agent)
	req.Header.Set("Origin", c.base)
	req.Header.Set("Referer", c.base+"/")
	req.Header.Set("X-YouTube-Client-Name", as.id)
	req.Header.Set("X-YouTube-Client-Version", as.version)
	if visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", visitor)
	}
	if signed != nil {
		req.Header.Set("Cookie", signed.cookie)
		req.Header.Set("Authorization", signed.authorization(time.Now(), c.base))
		req.Header.Set("X-Goog-AuthUser", "0")
	}
	resp, err := c.api.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrOffline
	}
	defer resp.Body.Close()
	if signed != nil && resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrSignedOut
	}
	// Searching needs no account, so a refused search is YouTube turning this
	// PC away for a while, as it does after many in a row.
	if resp.StatusCode == http.StatusTooManyRequests || endpoint == "search" && resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w (HTTP %d)", ErrRefused, resp.StatusCode)
	}
	if signed == nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
		return nil, fmt.Errorf("YouTube Music only shows this to a signed-in account (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("YouTube Music answered HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	if err != nil {
		return nil, ErrOffline
	}
	if len(data) > responseLimit {
		return nil, errors.New("YouTube Music sent too much")
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, errors.New("YouTube Music sent something unreadable")
	}
	// Only a stranger's visitor number is kept: it is sent with audio requests,
	// which must not be tied to the account.
	if v := str(root, "responseContext", "visitorData"); v != "" && signed == nil {
		c.mu.Lock()
		if c.visitor == "" && !c.limited[v] {
			c.visitor = v
		}
		c.mu.Unlock()
	}
	return root, nil
}

// ValidID reports whether id can be a video, browse or playlist identifier.
func ValidID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	return strings.IndexFunc(id, func(r rune) bool {
		return !(r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	}) < 0
}
