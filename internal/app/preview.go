package app

import (
	"slices"

	"museflow/internal/ytm"
)

// Listening to a suggestion before choosing it. The song plays without being
// remembered, and what was queued before comes back, paused, afterwards.

type preview struct {
	on bool
	// id is the song being tried.
	id int

	queue, slots    []int
	index, current  int
	position        float64
	shuffle         bool
	repeat          repeat
	origin          int
	before          []queued
	topUp, quiet    bool
	originalFilling string
}

// unheard says what is playing is not to be remembered: it is only being
// tried, or a private session is on.
func (a *App) unheard() bool { return a.review.preview.on || a.lib.Settings().Private }

// trying says the item is the one being listened to.
func (a *App) trying(item ytm.Item) bool {
	p := &a.review.preview
	return p.on && p.id == a.current && p.id == a.songID(item) && (a.player.Playing() || a.loading == p.id)
}

// tryOut plays a suggestion, or pauses it if it is the one playing.
func (a *App) tryOut(item ytm.Item) {
	p := &a.review.preview
	id := a.songID(item)
	if p.on && p.id == id && a.current == id && (a.player.Loaded() || a.loading == id) {
		a.toggle()
		return
	}
	if !p.on {
		*p = preview{on: true, queue: slices.Clone(a.queue), slots: slices.Clone(a.slots), index: a.index, current: a.current,
			position: a.position(), shuffle: a.shuffle, repeat: a.repeat, origin: a.origin, before: slices.Clone(a.before),
			topUp: a.topUp, quiet: a.quiet, originalFilling: a.filling}
	}
	p.id = id
	a.newQueue([]int{id}, 0)
	// One song, once: nothing follows it and nothing is fetched to.
	a.shuffle, a.repeat, a.topUp, a.quiet = false, repeatOff, false, true
	a.playIndex(a.index)
}

// endPreview brings back what was queued. Something else chosen meanwhile
// stays as it is.
func (a *App) endPreview() {
	p := a.review.preview
	if !p.on {
		return
	}
	a.review.preview = preview{}
	if a.current != p.id {
		return
	}
	a.cancelLoad()
	a.player.Stop()
	a.queue, a.slots, a.index, a.current = p.queue, p.slots, p.index, p.current
	a.shuffle, a.repeat, a.origin, a.before = p.shuffle, p.repeat, p.origin, p.before
	a.topUp, a.quiet, a.filling = p.topUp, p.quiet, p.originalFilling
	a.resume = p.position
	a.queueSeq++
}
