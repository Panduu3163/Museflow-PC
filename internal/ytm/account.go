package ytm

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrSignedOut means there is no session, or YouTube no longer accepts it.
var ErrSignedOut = errors.New("the YouTube Music session has ended; sign in again")

// session is what a signed-in request is stamped with. It prints as nothing,
// so that it cannot reach a log.
type session struct {
	cookie, sapisid string
}

func (session) String() string   { return "ytm.session(hidden)" }
func (session) GoString() string { return "ytm.session(hidden)" }

func newSession(cookie string) (*session, error) {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" || strings.ContainsAny(cookie, "\r\n") {
		return nil, errors.New("that is not a session cookie")
	}
	for part := range strings.SplitSeq(cookie, ";") {
		if key, value, ok := strings.Cut(strings.TrimSpace(part), "="); ok && key == "SAPISID" && value != "" {
			return &session{cookie: cookie, sapisid: strings.Trim(value, `"`)}, nil
		}
	}
	return nil, errors.New("that session is not signed in")
}

// authorization is the proof the web player sends along with its cookie.
func (s *session) authorization(at time.Time, origin string) string {
	digest := sha1.Sum(fmt.Appendf(nil, "%d %s %s", at.Unix(), s.sapisid, origin))
	return fmt.Sprintf("SAPISIDHASH %d_%s", at.Unix(), hex.EncodeToString(digest[:]))
}

// SetSession signs requests with a YouTube cookie from now on; an empty one
// signs out. The audio of songs is still asked for without it.
func (c *Client) SetSession(cookie string) error {
	var next *session
	if cookie != "" {
		s, err := newSession(cookie)
		if err != nil {
			return err
		}
		next = s
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.session = next
	return nil
}

// SignedIn reports whether a session is in use.
func (c *Client) SignedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session != nil
}

// Account says who is signed in.
type Account struct {
	Name, Handle, Photo string
}

// Account asks who the session belongs to; ErrSignedOut when nobody.
func (c *Client) Account(ctx context.Context) (Account, error) {
	if !c.SignedIn() {
		return Account{}, ErrSignedOut
	}
	root, err := c.post(ctx, webMusic, "account/account_menu", nil, nil)
	if err != nil {
		return Account{}, err
	}
	var out Account
	if header := find(root, "activeAccountHeaderRenderer"); header != nil {
		out = Account{Name: text(header["accountName"]), Handle: text(header["channelHandle"]), Photo: thumbnail(header["accountPhoto"])}
	}
	if out.Name != "" {
		return out, nil
	}
	// Only YouTube saying so counts as signed out; an answer of another shape
	// must not end a session that may well be good.
	if loggedIn(root) == "0" {
		return Account{}, ErrSignedOut
	}
	return Account{}, errors.New("YouTube Music did not say who is signed in")
}

// loggedIn is what an answer says about the session: "1", "0" or nothing.
func loggedIn(root map[string]any) string {
	for _, service := range list(root, "responseContext", "serviceTrackingParams") {
		for _, param := range list(service, "params") {
			if str(param, "key") == "logged_in" {
				return str(param, "value")
			}
		}
	}
	return ""
}

// Shelf is one part of the signed-in library.
type Shelf int

// The parts of the library.
const (
	LikedSongs Shelf = iota
	SavedPlaylists
	SavedAlbums
	FollowedArtists
	History
)

var shelfIDs = []string{"VLLM", "FEmusic_liked_playlists", "FEmusic_liked_albums", "FEmusic_library_corpus_track_artists", "FEmusic_history"}

// Library lists a part of the signed-in user's library. An empty list is not
// an error.
func (c *Client) Library(ctx context.Context, shelf Shelf) ([]Item, error) {
	if !c.SignedIn() {
		return nil, ErrSignedOut
	}
	if shelf < 0 || int(shelf) >= len(shelfIDs) {
		return nil, errors.New("there is no such part of the library")
	}
	root, err := c.post(ctx, webMusic, "browse", nil, map[string]any{"browseId": shelfIDs[shelf]})
	if err != nil {
		return nil, err
	}
	return c.rest(ctx, root, items(root)), nil
}

// The pages of a long list beyond this are left out: a thousand songs.
const morePages = 10

func nextToken(root map[string]any) string {
	if token := continuation(root); token != "" {
		return token
	}
	if item := find(root, "continuationItemRenderer"); item != nil {
		if command := find(item, "continuationCommand"); command != nil {
			return str(command, "token")
		}
	}
	return ""
}

// rest follows a list's continuations, adding to what the first page held.
// What has arrived is kept if a later page fails.
func (c *Client) rest(ctx context.Context, root map[string]any, have []Item) []Item {
	seen := map[string]bool{}
	for _, item := range have {
		seen[item.VideoID+item.BrowseID] = true
	}
	// Below a playlist's songs the page offers other playlists like it, and more
	// of those on request: only the song list's own way on is followed.
	from := root
	if list := find(root, "musicPlaylistShelfRenderer"); list != nil {
		from = list
	}
	token := nextToken(from)
	for range morePages {
		if token == "" {
			break
		}
		more, err := c.post(ctx, webMusic, "browse", nil, map[string]any{"continuation": token})
		if err != nil {
			break
		}
		for _, item := range items(more) {
			if key := item.VideoID + item.BrowseID; !seen[key] {
				seen[key] = true
				have = append(have, item)
			}
		}
		if next := nextToken(more); next != token {
			token = next
		} else {
			break
		}
	}
	return have
}

// Rate likes a song on the signed-in account, or takes the like away.
func (c *Client) Rate(ctx context.Context, videoID string, like bool) error {
	if !c.SignedIn() {
		return ErrSignedOut
	}
	if !ValidID(videoID) {
		return errors.New("that song has no address")
	}
	endpoint := "like/removelike"
	if like {
		endpoint = "like/like"
	}
	_, err := c.post(ctx, webMusic, endpoint, nil, map[string]any{"target": map[string]any{"videoId": videoID}})
	return err
}
