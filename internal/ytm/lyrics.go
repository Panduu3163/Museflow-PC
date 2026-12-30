package ytm

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// YouTube Music's own words, found by the song's ID, so that they are never
// another song's. The phone player's answer has them timed, the web player's
// only as text.
var (
	androidMusic = device{name: "ANDROID_MUSIC", id: "21", version: "7.21.50", anonymous: true,
		agent: "com.google.android.apps.youtube.music/7.21.50 (Linux; U; Android 14) gzip"}
)

// TimedLine is a line of words and the second it is sung at.
type TimedLine struct {
	At   float64
	Text string
}

// Lyrics returns the words YouTube Music has for a song: timed where it has
// them, and as text. Neither is an error when it has none.
func (c *Client) Lyrics(ctx context.Context, videoID string) (timed []TimedLine, text string, err error) {
	if !ValidID(videoID) {
		return nil, "", errors.New("that song has no address")
	}
	root, err := c.post(ctx, stranger, "next", nil, map[string]any{"videoId": videoID, "isAudioOnly": true})
	if err != nil {
		return nil, "", err
	}
	page := lyricsPage(root)
	if page == "" {
		return nil, "", nil
	}
	if phone, err := c.post(ctx, androidMusic, "browse", nil, map[string]any{"browseId": page}); err == nil {
		if timed = timedLines(phone); len(timed) > 0 {
			return timed, "", nil
		}
	}
	web, err := c.post(ctx, stranger, "browse", nil, map[string]any{"browseId": page})
	if err != nil {
		return nil, "", err
	}
	if shelf := find(web, "musicDescriptionShelfRenderer"); shelf != nil {
		var out strings.Builder
		for _, run := range list(shelf, "description", "runs") {
			out.WriteString(str(run, "text"))
		}
		text = strings.TrimSpace(out.String())
	}
	return nil, text, nil
}

// lyricsPage is the address of the "Lyrics" tab of a song's page.
func lyricsPage(root map[string]any) (id string) {
	walk(root, 0, func(key string, value map[string]any) bool {
		if id != "" {
			return true
		}
		if key == "browseEndpoint" &&
			str(value, "browseEndpointContextSupportedConfigs", "browseEndpointContextMusicConfig", "pageType") == "MUSIC_PAGE_TYPE_TRACK_LYRICS" {
			id = str(value, "browseId")
			return true
		}
		return false
	})
	return id
}

func timedLines(root map[string]any) []TimedLine {
	var out []TimedLine
	var look func(v any, depth int)
	look = func(v any, depth int) {
		if depth > depthLimit || len(out) > 0 {
			return
		}
		switch value := v.(type) {
		case map[string]any:
			if data, ok := value["timedLyricsData"].([]any); ok {
				for _, entry := range data {
					start, err := strconv.ParseInt(str(entry, "cueRange", "startTimeMilliseconds"), 10, 64)
					if err == nil && start >= 0 {
						out = append(out, TimedLine{At: float64(start) / 1000, Text: strings.TrimSpace(str(entry, "lyricLine"))})
					}
				}
				return
			}
			for _, inner := range value {
				look(inner, depth+1)
			}
		case []any:
			for _, inner := range value {
				look(inner, depth+1)
			}
		}
	}
	look(root, 0)
	return out
}
