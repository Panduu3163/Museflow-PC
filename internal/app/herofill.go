package app

import (
	"slices"

	"museflow/internal/ytm"
)

// heroSongs are the songs of Home's large covers: the listener's own, and when
// those are fewer than take turns there, recommendations from YouTube Music
// after them. Those picked for this listener come first, then more from their
// artists, then the songs of the online home.
func (a *App) heroSongs() []int {
	out := a.home_.featured
	if !a.web() || len(out) >= featuredCount {
		return out
	}
	out = slices.Clone(out)
	have := map[string]bool{}
	for _, id := range out {
		if t, ok := a.track(id); ok && t.Video != "" {
			have[t.Video] = true
		}
	}
	add := func(items []ytm.Item) {
		for _, item := range items {
			if len(out) >= featuredCount {
				return
			}
			if item.Kind != ytm.Song || item.VideoID == "" || have[item.VideoID] {
				continue
			}
			have[item.VideoID] = true
			// A song already known keeps what was learnt about it since, such
			// as its length, which registering it again would lose.
			id, known := a.videoIDs[item.VideoID]
			if !known {
				id, known = a.tempIDs[item.VideoID]
			}
			if !known {
				id = a.songID(item)
			}
			out = append(out, id)
		}
	}
	add(a.home_.picks.value)
	for _, row := range a.home_.more {
		add(row.songs.value)
	}
	add(a.feed.value.Songs())
	return out
}
