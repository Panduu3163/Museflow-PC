package app

import (
	"context"
	"log"
	"slices"
	"time"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

// Songs that are passed over: those disliked here, and those YouTube marks as
// made with AI. Only the player moving on by itself, or the next button, skips
// a disliked song; one picked by hand plays. An AI song is skipped however it
// came, as that setting asks.

// aiRun is how many marked songs are passed over in a row before playing stops,
// so that a list of nothing else does not run through for ever.
const aiRun = 8

// songKey names a song in a way that outlasts its number in the library.
func songKey(t library.Track) string {
	if t.Video != "" {
		return t.Video
	}
	return t.Path
}

func (a *App) disliked(t library.Track) bool {
	return slices.Contains(a.lib.Settings().Disliked, songKey(t))
}

func (a *App) setDisliked(t library.Track, on bool) {
	s := a.lib.Settings()
	key := songKey(t)
	list := slices.DeleteFunc(slices.Clone(s.Disliked), func(k string) bool { return k == key })
	if on {
		list = append(list, key)
	}
	s.Disliked = list
	a.lib.SetSettings(s)
	a.save()
}

// dislike marks a song or takes the mark off.
func (a *App) dislike(id int) {
	id = a.keep(id)
	t, ok := a.track(id)
	if !ok {
		return
	}
	on := !a.disliked(t)
	if on && t.Liked {
		a.like(id)
	}
	a.setDisliked(t, on)
	a.syncDislike(t.Video, on)
	if !on {
		a.say("Dislike removed")
		return
	}
	a.say("Disliked “" + t.Title + "”")
	if id == a.current && a.player.Playing() && a.lib.Settings().SkipDisliked {
		a.next(false)
	}
}

// syncDislike tells the account, when likes are shared with it.
func (a *App) syncDislike(videoID string, on bool) {
	if !a.account.signed || !a.web() || videoID == "" || a.lib.Settings().NoLikeSync {
		return
	}
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var err error
		if on {
			err = a.yt.Dislike(ctx, videoID)
		} else {
			err = a.yt.Rate(ctx, videoID, false)
		}
		if err != nil {
			a.update(func() { a.say("Kept here but not on YouTube Music: " + err.Error()) })
		}
	})
}

// skipped says whether a song is not to be played by itself.
func (a *App) skipped(t library.Track) bool {
	s := a.lib.Settings()
	return s.SkipDisliked && a.disliked(t) || s.SkipAI && t.Video != "" && a.ai[t.Video]
}

// following is the first place in the queue from i on whose song is not
// skipped, or the queue's length.
func (a *App) following(i int) int {
	for ; i < len(a.queue); i++ {
		if t, ok := a.track(a.queue[i]); !ok || !a.skipped(t) {
			return i
		}
	}
	return max(i, len(a.queue))
}

// wanted leaves skipped songs out of what the radio suggests.
func (a *App) wanted(items []ytm.Item) []ytm.Item {
	s := a.lib.Settings()
	if !s.SkipDisliked && !s.SkipAI {
		return items
	}
	return slices.DeleteFunc(slices.Clone(items), func(item ytm.Item) bool {
		return s.SkipDisliked && slices.Contains(s.Disliked, item.VideoID) || s.SkipAI && a.ai[item.VideoID]
	})
}

// checkAI finds out whether the song starting is marked, and moves on if so.
func (a *App) checkAI(t library.Track) {
	if !a.lib.Settings().SkipAI || t.Video == "" {
		return
	}
	if marked, known := a.ai[t.Video]; known {
		a.judged(t.Video, marked)
		return
	}
	a.askAI(t.Video)
}

// askNextAI looks ahead, so that a marked song is passed over before it starts.
func (a *App) askNextAI() {
	if !a.lib.Settings().SkipAI || !a.player.Playing() {
		return
	}
	at := a.following(a.index + 1)
	if at >= len(a.queue) {
		return
	}
	if t, ok := a.track(a.queue[at]); ok && t.Video != "" {
		if _, known := a.ai[t.Video]; !known {
			a.askAI(t.Video)
		}
	}
}

// askAI asks once; a failed question is asked again when the song next starts.
func (a *App) askAI(video string) {
	if !a.web() || a.aiAsked[video] {
		return
	}
	if a.aiAsked == nil {
		a.aiAsked, a.ai = map[string]bool{}, map[string]bool{}
	}
	a.aiAsked[video] = true
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		marked, err := a.yt.MadeWithAI(ctx, video)
		a.update(func() {
			if err != nil {
				log.Printf("asking whether %s was made with AI: %v", video, err)
				// Left noted while this song is on, so that it is not asked
				// four times a second.
				if t, ok := a.track(a.current); !ok || t.Video != video {
					delete(a.aiAsked, video)
				}
				return
			}
			delete(a.aiAsked, video)
			a.ai[video] = marked
			if t, ok := a.track(a.current); ok && t.Video == video {
				a.judged(video, marked)
			}
		})
	})
}

// judged acts on what is known of the song playing.
func (a *App) judged(video string, marked bool) {
	if !marked {
		a.aiSkips = 0
		return
	}
	t, ok := a.track(a.current)
	if !ok || t.Video != video || !a.player.Loaded() {
		return
	}
	a.aiSkips++
	a.say("Skipped “" + t.Title + "”: YouTube marks it as made with AI")
	if a.aiSkips > aiRun {
		a.player.Stop()
		return
	}
	// Not from inside the start of this song.
	a.spawn(func() {
		a.update(func() {
			if now, ok := a.track(a.current); ok && now.Video == video {
				a.next(false)
			}
		})
	})
}
