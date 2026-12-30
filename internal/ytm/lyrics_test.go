package ytm

import (
	"encoding/json"
	"testing"
)

func TestTheLyricsTabAndItsTimedLinesAreFound(t *testing.T) {
	read := func(page string) (root map[string]any) {
		if err := json.Unmarshal([]byte(page), &root); err != nil {
			t.Fatal(err)
		}
		return root
	}
	next := read(`{"tabs":[{"tabRenderer":{"endpoint":{"browseEndpoint":{"browseId":"MPTRt_other","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_TRACK_RELATED"}}}}}},
		{"tabRenderer":{"endpoint":{"browseEndpoint":{"browseId":"MPLYt_words","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_TRACK_LYRICS"}}}}}}]}`)
	if page := lyricsPage(next); page != "MPLYt_words" {
		t.Fatal(page)
	}
	lines := timedLines(read(`{"a":{"b":{"timedLyricsData":[{"lyricLine":"one","cueRange":{"startTimeMilliseconds":"1500"}},{"lyricLine":"two","cueRange":{"startTimeMilliseconds":"3000"}}]}}}`))
	if len(lines) != 2 || lines[0] != (TimedLine{1.5, "one"}) {
		t.Fatalf("%+v", lines)
	}
}
