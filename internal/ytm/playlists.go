package ytm

import (
	"context"
	"errors"
	"strings"
)

// PlaylistID is the id a playlist is edited by, from the id its page has.
func PlaylistID(browseID string) string { return strings.TrimPrefix(browseID, "VL") }

// Editable reports whether songs can be put on the playlist: the automatic
// ones (liked songs, saved episodes, mixes) cannot.
func Editable(browseID string) bool {
	id := PlaylistID(browseID)
	return ValidID(id) && id != "LM" && id != "SE" && !strings.HasPrefix(id, "RD")
}

var errRefused = errors.New("YouTube Music did not accept the change; the playlist may belong to someone else")

func (c *Client) edit(ctx context.Context, playlistID string, action map[string]any) error {
	if !c.SignedIn() {
		return ErrSignedOut
	}
	id := PlaylistID(playlistID)
	if !ValidID(id) {
		return errors.New("that playlist has no address")
	}
	root, err := c.post(ctx, webMusic, "browse/edit_playlist", nil, map[string]any{"playlistId": id, "actions": []any{action}})
	if err != nil {
		return err
	}
	if str(root, "status") != "STATUS_SUCCEEDED" {
		return errRefused
	}
	return nil
}

// AddToPlaylist puts a song at the end of one of the account's playlists.
func (c *Client) AddToPlaylist(ctx context.Context, playlistID, videoID string) error {
	if !ValidID(videoID) {
		return errors.New("that song has no address")
	}
	return c.edit(ctx, playlistID, map[string]any{"action": "ACTION_ADD_VIDEO", "addedVideoId": videoID})
}

// RemoveFromPlaylist takes one entry off a playlist. entry is the item's
// SetID, which tells two entries of the same song apart.
func (c *Client) RemoveFromPlaylist(ctx context.Context, playlistID, videoID, entry string) error {
	if !ValidID(videoID) || !ValidID(entry) {
		return errors.New("that song is not an entry of this playlist")
	}
	return c.edit(ctx, playlistID, map[string]any{"action": "ACTION_REMOVE_VIDEO", "removedVideoId": videoID, "setVideoId": entry})
}

// CreatePlaylist makes a private playlist on the account holding the songs,
// and returns the id of its page.
func (c *Client) CreatePlaylist(ctx context.Context, title string, videoIDs []string) (string, error) {
	if !c.SignedIn() {
		return "", ErrSignedOut
	}
	title = clean(title)
	if title == "" {
		return "", errors.New("a playlist needs a name")
	}
	ids := []string{}
	for _, id := range videoIDs {
		if ValidID(id) {
			ids = append(ids, id)
		}
	}
	root, err := c.post(ctx, webMusic, "playlist/create", nil, map[string]any{"title": title, "privacyStatus": "PRIVATE", "videoIds": ids})
	if err != nil {
		return "", err
	}
	id := str(root, "playlistId")
	if !ValidID(id) {
		return "", errRefused
	}
	return "VL" + id, nil
}
