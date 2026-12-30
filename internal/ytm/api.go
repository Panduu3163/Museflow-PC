package ytm

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// Filter narrows a search to one kind of result.
type Filter int

// The search filters, in the order they are offered.
const (
	All Filter = iota
	Songs
	Albums
	Artists
	Playlists
)

// FilterNames are the labels of the filters.
var FilterNames = []string{"All", "Songs", "Albums", "Artists", "Playlists"}

// The web player's codes for its filter chips, as a search answer gives
// them. Older codes are silently ignored; the live test notices that.
var filterParams = []string{
	"",
	"EgWKAQIIAWoSEAUQCRAOEAMQBBAKEBUQEBAR",
	"EgWKAQIYAWoSEAUQCRAOEAMQBBAKEBUQEBAR",
	"EgWKAQIgAWoSEAUQCRAOEAMQBBAKEBUQEBAR",
	"EgeKAQQoAEABahIQBRAJEA4QAxAEEAoQFRAQEBE%3D",
}

// Search looks the catalogue up.
func (c *Client) Search(ctx context.Context, query string, filter Filter) ([]Section, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	payload := map[string]any{"query": query}
	if filter > All && int(filter) < len(filterParams) {
		payload["params"] = filterParams[filter]
	}
	root, err := c.post(ctx, webMusic, "search", nil, payload)
	if err != nil {
		return nil, err
	}
	out := sections(root)
	if len(out) == 0 && root["contents"] == nil {
		return nil, errors.New("YouTube Music sent an unfamiliar answer to the search")
	}
	return out, nil
}

// Suggestions completes what has been typed so far.
func (c *Client) Suggestions(ctx context.Context, input string) ([]string, error) {
	root, err := c.post(ctx, webMusic, "music/get_search_suggestions", nil, map[string]any{"input": input})
	if err != nil {
		return nil, err
	}
	var out []string
	walk(root, 0, func(key string, r map[string]any) bool {
		if key != "searchSuggestionRenderer" {
			return false
		}
		if s := text(r["suggestion"]); s != "" && len(out) < 8 {
			out = append(out, s)
		}
		return true
	})
	return out, nil
}

func (c *Client) browse(ctx context.Context, id, params string) (Page, error) {
	payload := map[string]any{"browseId": id}
	if params != "" {
		payload["params"] = params
	}
	root, err := c.post(ctx, webMusic, "browse", nil, payload)
	if err != nil {
		return Page{}, err
	}
	page := parsePage(root)
	// The home page sends a few rows at a time; take two more helpings.
	token := continuation(root)
	for range 2 {
		if id != "FEmusic_home" || token == "" {
			break
		}
		more, err := c.post(ctx, webMusic, "browse", url.Values{"continuation": {token}, "ctoken": {token}, "type": {"next"}}, nil)
		if err != nil {
			break // what has arrived is worth showing
		}
		page.Sections = append(page.Sections, sections(more)...)
		token = continuation(more)
	}
	// A long playlist comes in parts.
	if strings.HasPrefix(id, "VL") {
		if last := len(page.Sections) - 1; last >= 0 {
			page.Sections[last].Items = c.rest(ctx, root, page.Sections[last].Items)
		}
	}
	return page, nil
}

func continuation(root map[string]any) string {
	if data := find(root, "nextContinuationData"); data != nil {
		return str(data, "continuation")
	}
	return ""
}

// Home is the start page; params is a chip's, or empty.
func (c *Client) Home(ctx context.Context, params string) (Page, error) {
	return c.browse(ctx, "FEmusic_home", params)
}

// Open reads an artist, album or playlist page.
func (c *Client) Open(ctx context.Context, browseID string) (Page, error) {
	if !ValidID(browseID) {
		return Page{}, errors.New("that page has no address")
	}
	// "MPLAUC…" is an artist as the account's library shows them, which
	// needs that account; the public page is the same id without "MPLA".
	if strings.HasPrefix(browseID, "MPLAUC") {
		browseID = strings.TrimPrefix(browseID, "MPLA")
	}
	page, err := c.browse(ctx, browseID, "")
	// YouTube now and then answers with nothing and gives the page when asked
	// again.
	if err == nil && len(page.Sections) == 0 && ctx.Err() == nil {
		page, err = c.browse(ctx, browseID, "")
	}
	if err == nil && len(page.Sections) == 0 {
		err = errors.New("that page is empty")
	}
	return page, err
}

// Radio is the song itself followed by ones like it.
func (c *Client) Radio(ctx context.Context, videoID string) ([]Item, error) {
	if !ValidID(videoID) {
		return nil, errors.New("that song has no address")
	}
	root, err := c.post(ctx, webMusic, "next", nil, map[string]any{
		"videoId": videoID, "playlistId": "RDAMVM" + videoID, "isAudioOnly": true,
	})
	if err != nil {
		return nil, err
	}
	return items(root), nil
}
