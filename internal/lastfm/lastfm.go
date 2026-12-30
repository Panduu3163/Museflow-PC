// Package lastfm talks to Last.fm's scrobbling API with the user's own key,
// as Echo Music Desktop does.
package lastfm

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	apiRoot  = "https://ws.audioscrobbler.com/2.0/"
	authPage = "https://www.last.fm/api/auth/"
	// KeyPage is where a key of one's own is made.
	KeyPage = "https://www.last.fm/api/account/create"
	// Batch is the most plays sent at once.
	Batch = 50
)

// Client is one user's key and secret.
type Client struct {
	Key, Secret string
	// Root replaces the service's address in tests.
	Root string
	HTTP *http.Client
}

// Play is one song heard.
type Play struct {
	Artist  string    `json:"artist"`
	Title   string    `json:"title"`
	Album   string    `json:"album,omitempty"`
	Seconds int       `json:"seconds,omitempty"`
	Started time.Time `json:"started"`
}

// Error is Last.fm's own refusal.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("Last.fm: %s (%d)", e.Message, e.Code) }

func code(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// Waiting says the user has not yet allowed the app in the browser.
func Waiting(err error) bool { return code(err) == 14 }

// SignedOut says the session no longer works.
func SignedOut(err error) bool { return code(err) == 4 || code(err) == 9 }

// Later says the same request may work another time.
func Later(err error) bool {
	switch code(err) {
	case 0:
		return err != nil // the network, or a server that did not answer
	case 8, 11, 16, 29:
		return true
	}
	return false
}

// sign is the request's signature: every parameter but the format, in order,
// then the secret.
func sign(params url.Values, secret string) string {
	names := make([]string, 0, len(params))
	for name := range params {
		if name != "format" && name != "api_sig" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString(name)
		b.WriteString(params.Get(name))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// AuthURL is the page where the user allows the token.
func (c *Client) AuthURL(token string) string {
	return authPage + "?api_key=" + url.QueryEscape(c.Key) + "&token=" + url.QueryEscape(token)
}

// Token starts a sign-in.
func (c *Client) Token(ctx context.Context) (string, error) {
	var out struct{ Token string }
	if err := c.call(ctx, "auth.getToken", url.Values{}, "", &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errors.New("Last.fm sent no token")
	}
	return out.Token, nil
}

// Session finishes a sign-in once the token is allowed.
func (c *Client) Session(ctx context.Context, token string) (name, key string, err error) {
	var out struct {
		Session struct{ Name, Key string }
	}
	if err := c.call(ctx, "auth.getSession", url.Values{"token": {token}}, "", &out); err != nil {
		return "", "", err
	}
	if out.Session.Key == "" {
		return "", "", errors.New("Last.fm sent no session")
	}
	return out.Session.Name, out.Session.Key, nil
}

func set(params url.Values, suffix string, p Play) {
	params.Set("artist"+suffix, p.Artist)
	params.Set("track"+suffix, p.Title)
	if p.Album != "" {
		params.Set("album"+suffix, p.Album)
	}
	if p.Seconds > 0 {
		params.Set("duration"+suffix, strconv.Itoa(p.Seconds))
	}
}

// NowPlaying shows a song on the profile while it plays.
func (c *Client) NowPlaying(ctx context.Context, session string, p Play) error {
	params := url.Values{}
	set(params, "", p)
	return c.call(ctx, "track.updateNowPlaying", params, session, nil)
}

// Scrobble records up to Batch plays.
func (c *Client) Scrobble(ctx context.Context, session string, plays []Play) error {
	if len(plays) == 0 || len(plays) > Batch {
		return fmt.Errorf("%d plays cannot be sent at once", len(plays))
	}
	params := url.Values{}
	for i, p := range plays {
		suffix := "[" + strconv.Itoa(i) + "]"
		set(params, suffix, p)
		params.Set("timestamp"+suffix, strconv.FormatInt(p.Started.Unix(), 10))
	}
	return c.call(ctx, "track.scrobble", params, session, nil)
}

func (c *Client) call(ctx context.Context, method string, params url.Values, session string, out any) error {
	if c.Key == "" || c.Secret == "" {
		return errors.New("Last.fm has no key yet")
	}
	params.Set("method", method)
	params.Set("api_key", c.Key)
	if session != "" {
		params.Set("sk", session)
	}
	params.Set("api_sig", sign(params, c.Secret))
	params.Set("format", "json")
	root, client := c.Root, c.HTTP
	if root == "" {
		root = apiRoot
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, root, strings.NewReader(params.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(request)
	if err != nil {
		return errors.New("Last.fm could not be reached")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return errors.New("Last.fm could not be read")
	}
	var refused struct {
		Code    int    `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &refused) == nil && refused.Code != 0 {
		return &Error{refused.Code, refused.Message}
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Last.fm answered HTTP %d", response.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return errors.New("Last.fm sent something unreadable")
	}
	return nil
}
