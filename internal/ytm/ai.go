package ytm

import (
	"context"
	"errors"
	"strings"
)

// The web player says on a song's page whether it was made with AI. The music
// player's own pages do not carry the mark.
var webPlain = device{name: "WEB", id: "1", version: "2.20250219.01.00", agent: browserAgent, anonymous: true}

// MadeWithAI says whether YouTube marks a song as made or altered with AI.
// Music that was not labelled is not found out.
func (c *Client) MadeWithAI(ctx context.Context, videoID string) (bool, error) {
	if !ValidID(videoID) {
		return false, errors.New("that song has no address")
	}
	root, err := c.post(ctx, webPlain, "next", nil, map[string]any{"videoId": videoID})
	if err != nil {
		return false, err
	}
	marked, known := aiMark(root)
	if !known {
		return false, errors.New("YouTube did not say about that song")
	}
	return marked, nil
}

// aiMark reads the badges under the title; known is false for an answer that
// has no such part.
func aiMark(root map[string]any) (marked, known bool) {
	primary := find(root, "videoPrimaryInfoRenderer")
	if primary == nil {
		return false, false
	}
	for _, badge := range list(primary, "badges") {
		renderer := at(badge, "metadataBadgeRenderer")
		label := strings.TrimSpace(str(renderer, "label"))
		spoken := strings.ToUpper(str(renderer, "accessibilityData", "label"))
		if str(renderer, "icon", "iconType") == "INFO" && (strings.EqualFold(label, "AI") || strings.HasPrefix(spoken, "AI:")) {
			return true, true
		}
	}
	return false, true
}

// Dislike marks a song on the signed-in account; Rate with false takes it off.
func (c *Client) Dislike(ctx context.Context, videoID string) error {
	if !c.SignedIn() {
		return ErrSignedOut
	}
	if !ValidID(videoID) {
		return errors.New("that song has no address")
	}
	_, err := c.post(ctx, webMusic, "like/dislike", nil, map[string]any{"target": map[string]any{"videoId": videoID}})
	return err
}
