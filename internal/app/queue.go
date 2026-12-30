package app

import (
	"context"
	"log"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

// The queue follows the phone app. It holds 51 songs. A list plays in its own
// order, and radio fills what is left; a song chosen alone is followed by
// songs like it. "Play next" comes right after the song playing, and "Add to
// queue" after those, ahead of the list. Offline, the songs on this PC carry
// it on.

const queueCap = 51

// How a song came to be in the queue.
const (
	slotList  = iota // from the list or radio it was started from
	slotNext         // asked to play next
	slotAdded        // added to the queue
)

// What the queue was started from, which says what may carry it on.
const (
	originOnline    = iota // radio
	originDevice           // other songs on this PC
	originDownloads        // other downloads
)

type queued struct{ id, slot int }

// queueUndo is what the queue held before something was taken out of it.
type queueUndo struct {
	entries []queued
	index   int
	what    string
	until   time.Time
}

const undoFor = 5 * time.Second

func (a *App) queueEntries() []queued {
	out := make([]queued, len(a.queue))
	for i, id := range a.queue {
		out[i] = queued{id: id}
		if i < len(a.slots) {
			out[i].slot = a.slots[i]
		}
	}
	return out
}

func (a *App) setQueue(entries []queued) {
	a.queue, a.slots = make([]int, len(entries)), make([]int, len(entries))
	for i, e := range entries {
		a.queue[i], a.slots[i] = e.id, e.slot
	}
}

// windowStart is where the part of a long list that the queue holds begins:
// as much before the chosen song as after it, as far as the ends allow.
func windowStart(n, chosen int) int {
	if n <= queueCap {
		return 0
	}
	return max(0, min(chosen-queueCap/2, n-queueCap))
}

// newQueue makes a queue of a list, to be played from the song at start.
func (a *App) newQueue(ids []int, start int) {
	start = max(0, min(start, len(ids)-1))
	first := windowStart(len(ids), start)
	ids, start = ids[first:min(len(ids), first+queueCap)], start-first
	entries := make([]queued, len(ids))
	for i, id := range ids {
		entries[i] = queued{id: id}
	}
	a.setQueue(entries)
	a.index = start
	a.queueSeq++
	a.filling, a.undo, a.before = "", nil, nil
	a.quiet, a.topUp, a.failures = false, true, 0
	a.origin = originOnline
	if t, ok := a.track(ids[start]); ok {
		switch {
		case t.Video == "":
			a.origin = originDevice
		case !a.web():
			a.origin = originDownloads
		}
	}
	if a.origin != originOnline {
		a.fillFromPC()
	}
	if a.shuffle {
		a.mix()
	}
}

// onPC are the songs that may carry on a queue without the internet.
func (a *App) onPC(origin int) []int {
	if origin == originDownloads {
		return a.lists.downloads
	}
	var out []int
	for _, id := range a.lists.all {
		if t, ok := a.track(id); ok && t.Video == "" {
			out = append(out, id)
		}
	}
	return out
}

// fillFromPC fills a queue of songs on this PC with the others there, and
// comes round again when there are not enough.
func (a *App) fillFromPC() {
	have := map[int]bool{}
	for _, id := range a.queue {
		have[id] = true
	}
	entries := a.queueEntries()
	for _, id := range a.onPC(a.origin) {
		if len(entries) < queueCap && !have[id] {
			have[id] = true
			entries = append(entries, queued{id: id})
		}
	}
	for cycle, i := slices.Clone(entries), 0; len(cycle) > 1 && len(entries) < queueCap; i++ {
		entries = append(entries, cycle[i%len(cycle)])
	}
	a.setQueue(entries)
}

// ----- editing -----

// The queue is edited only after the song that is playing: what has played
// stays as it was.
func (a *App) upcoming(i int) bool { return i > a.index && i < len(a.queue) }

// makeRoom drops the song farthest from the one playing from a full queue.
func (a *App) makeRoom() {
	for len(a.queue) >= queueCap {
		entries := a.queueEntries()
		if a.index >= len(entries)/2 {
			entries = entries[1:]
			a.index--
		} else {
			entries = entries[:len(entries)-1]
		}
		a.setQueue(entries)
	}
}

func (a *App) playNext(id int) {
	if len(a.queue) == 0 {
		a.playList([]int{id}, 0)
		return
	}
	a.makeRoom()
	a.setQueue(slices.Insert(a.queueEntries(), a.index+1, queued{id, slotNext}))
	a.say("Plays next")
}

func (a *App) enqueue(id int) {
	if len(a.queue) == 0 {
		a.playList([]int{id}, 0)
		return
	}
	a.makeRoom()
	entries := a.queueEntries()
	at := a.index + 1
	for at < len(entries) && entries[at].slot != slotList {
		at++
	}
	a.setQueue(slices.Insert(entries, at, queued{id, slotAdded}))
	a.say("Added to queue")
}

func (a *App) keepForUndo(what string) {
	a.undo = &queueUndo{entries: a.queueEntries(), index: a.index, what: what, until: time.Now().Add(undoFor)}
}

// canUndo says something was just taken out of the queue.
func (a *App) canUndo() bool { return a.undo != nil && time.Now().Before(a.undo.until) }

// undoQueue puts back what was taken out, around the song playing now.
func (a *App) undoQueue() {
	if !a.canUndo() || a.index >= len(a.queue) {
		return
	}
	u, now := a.undo, a.queueEntries()[a.index]
	// The song playing may have moved on since.
	at := u.index
	if i := slices.IndexFunc(u.entries, func(e queued) bool { return e.id == now.id }); i >= 0 {
		at = i
	}
	entries := slices.Clone(u.entries)
	entries[at] = now
	a.setQueue(entries)
	a.index, a.undo, a.quiet = at, nil, false
}

func (a *App) removeQueued(i int) {
	if !a.upcoming(i) {
		return
	}
	a.keepForUndo("Undo remove")
	a.setQueue(slices.Delete(a.queueEntries(), i, i+1))
}

func (a *App) moveQueued(i, by int) {
	if !a.shuffle && a.upcoming(i) && a.upcoming(i+by) {
		entries := a.queueEntries()
		entries[i], entries[i+by] = entries[i+by], entries[i]
		a.setQueue(entries)
	}
}

// clearUpcoming leaves only the song playing, and nothing brings more until it
// is asked for.
func (a *App) clearUpcoming() {
	if len(a.queue) < 2 || a.index >= len(a.queue) {
		return
	}
	a.keepForUndo("Undo clear")
	a.setQueue(a.queueEntries()[a.index : a.index+1])
	a.index, a.quiet = 0, true
	a.queueSeq++
	a.filling, a.before = "", nil
}

// reorderUpcoming moves the dragged rows of what is still to come so that
// they sit before row to.
func (a *App) reorderUpcoming(rows []int, to int) {
	first := a.index + 1
	if first >= len(a.queue) || a.shuffle {
		return
	}
	entries := a.queueEntries()
	rest := entries[first:]
	moved := map[int]bool{}
	for _, r := range rows {
		if r >= 0 && r < len(rest) {
			moved[r] = true
		}
	}
	out := make([]queued, 0, len(rest))
	var picked []queued
	at := -1
	for i, e := range rest {
		if i == to {
			at = len(out)
		}
		if moved[i] {
			picked = append(picked, e)
		} else {
			out = append(out, e)
		}
	}
	if at < 0 {
		at = len(out)
	}
	out = slices.Insert(out, at, picked...)
	a.setQueue(append(entries[:first:first], out...))
	a.remember()
}

// ----- shuffle -----

// toggleShuffle mixes the queue, or puts it back in its own order.
func (a *App) toggleShuffle() {
	a.shuffle = !a.shuffle
	if a.shuffle {
		a.mix()
	} else {
		a.unmix()
	}
}

// balanced is an order in which each artist's songs are spread through the
// whole, so that one is not heard several times running.
func balanced(entries []queued, artist func(queued) string) []queued {
	groups := map[string][]queued{}
	var names []string
	for i, e := range entries {
		name := strings.ToLower(strings.TrimSpace(artist(e)))
		if name == "" {
			name = "_" + itoa(i)
		}
		if groups[name] == nil {
			names = append(names, name)
		}
		groups[name] = append(groups[name], e)
	}
	type placed struct {
		at float64
		e  queued
	}
	var all []placed
	for _, name := range names {
		group := groups[name]
		rand.Shuffle(len(group), func(i, j int) { group[i], group[j] = group[j], group[i] })
		step := 1 / float64(len(group))
		offset := rand.Float64() * step
		for i, e := range group {
			at := offset + float64(i)*step + (rand.Float64()-0.5)*step*0.2
			all = append(all, placed{max(0, min(1, at)), e})
		}
	}
	slices.SortStableFunc(all, func(x, y placed) int {
		switch {
		case x.at < y.at:
			return -1
		case x.at > y.at:
			return 1
		}
		return 0
	})
	out := make([]queued, len(all))
	for i, p := range all {
		out[i] = p.e
	}
	return out
}

// mix puts the song playing first and everything else, played or not, after it
// in a new order. What was asked for by hand stays right behind it.
func (a *App) mix() {
	if a.index >= len(a.queue) {
		return
	}
	entries := a.queueEntries()
	a.before = slices.Clone(entries)
	out := []queued{entries[a.index]}
	var rest []queued
	for i, e := range entries {
		switch {
		case i == a.index:
		case i > a.index && e.slot != slotList:
			out = append(out, e)
		default:
			rest = append(rest, e)
		}
	}
	out = append(out, balanced(rest, func(e queued) string {
		t, _ := a.track(e.id)
		return headArtist(t.Artist)
	})...)
	a.setQueue(out)
	a.index = 0
}

// unmix returns to the order from before the shuffle, keeping what has been
// added or removed since.
func (a *App) unmix() {
	before := a.before
	a.before = nil
	if before == nil || a.index >= len(a.queue) {
		return
	}
	entries := a.queueEntries()
	current := entries[a.index]
	left := map[int]int{}
	for _, e := range entries {
		left[e.id]++
	}
	var out []queued
	for _, e := range before {
		if left[e.id] > 0 {
			left[e.id]--
			out = append(out, e)
		}
	}
	var added []queued
	for _, e := range entries {
		if left[e.id] > 0 {
			left[e.id]--
			added = append(added, e)
		}
	}
	at := max(0, slices.IndexFunc(out, func(e queued) bool { return e.id == current.id }))
	out = slices.Insert(out, min(at+1, len(out)), added...)
	a.setQueue(out)
	a.index = at
}

// ----- carrying on -----

// keepGoing tops the queue up as the song t starts: straight after a new queue
// was made, and again on reaching its last song.
func (a *App) keepGoing(t library.Track) {
	if a.topUp && len(a.queue) < queueCap || a.index == len(a.queue)-1 && a.repeat == repeatOff {
		a.fill(t, false)
	}
}

// fill adds songs like t to the queue. With advance it then moves on to them.
// It reports whether it is doing so.
func (a *App) fill(t library.Track, advance bool) bool {
	if !a.web() || a.lib.Settings().NoAutoplay || t.Video == "" || a.quiet || a.origin != originOnline {
		return false
	}
	if a.filling == t.Video {
		return true
	}
	room := queueCap - len(a.queue)
	if room <= 0 {
		// Full, and at its end: what was heard long ago makes way.
		if a.index != len(a.queue)-1 {
			return false
		}
		room = 10
	}
	a.filling, a.topUp = t.Video, false
	seq, seed := a.queueSeq, a.tasteSeed(t.Video)
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		like, err := a.yt.Radio(ctx, t.Video)
		var taste []ytm.Item
		if seed != "" {
			taste, _ = a.yt.Radio(ctx, seed)
		}
		a.update(func() {
			// Only if the listener is still on the queue that asked.
			if a.queueSeq != seq {
				return
			}
			a.filling = ""
			if err != nil {
				log.Printf("radio for %s: %v", t.Video, err)
			}
			// A list that could get nothing comes round again rather than
			// stopping.
			a.addRadio(t, a.wanted(blend(like, taste)), room, err == nil || advance)
			if advance && a.current == t.ID && !a.player.Playing() && a.index+1 < len(a.queue) {
				a.playIndex(a.index + 1)
			}
		})
	})
	return true
}

// blend takes two songs like the one playing for each one to the listener's
// own taste.
func blend(like, taste []ytm.Item) []ytm.Item {
	var out []ytm.Item
	for i, j := 0, 0; i < len(like) || j < len(taste); {
		for range 2 {
			if i < len(like) {
				out = append(out, like[i])
				i++
			}
		}
		if j < len(taste) {
			out = append(out, taste[j])
			j++
		}
	}
	return out
}

// tasteSeed is one of the twenty most played online songs, the more played the
// likelier, to draw a long session towards the listener's own taste.
func (a *App) tasteSeed(exclude string) string {
	var videos []string
	var weights []int
	total := 0
	for _, t := range a.mostPlayed(20) {
		if t.Video != "" && t.Video != exclude {
			videos, weights = append(videos, t.Video), append(weights, max(1, t.Plays))
			total += max(1, t.Plays)
		}
	}
	// Too little history says nothing about taste.
	if len(videos) < 5 {
		return ""
	}
	i := 0
	for at := rand.IntN(total) - weights[0]; at >= 0; at -= weights[i] {
		i++
	}
	return videos[i]
}

func (a *App) mostPlayed(n int) []library.Track {
	var out []library.Track
	for _, t := range a.tracks {
		if t.Plays > 0 {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(x, y library.Track) int { return y.Plays - x.Plays })
	return out[:min(n, len(out))]
}

// rankRadio orders radio's offer: its own order counts most, familiar artists a
// little more, and songs heard lately or an artist running on count against.
func rankRadio(candidates []ytm.Item, limit int, familiar, recent map[string]bool) []ytm.Item {
	pool := slices.Clone(candidates[:min(256, len(candidates))])
	at := make([]int, len(pool))
	for i := range at {
		at[i] = i
	}
	count := float64(max(1, len(pool)))
	artist := func(i ytm.Item) string { return strings.ToLower(headArtist(i.Artist)) }
	var out []ytm.Item
	for len(out) < limit && len(pool) > 0 {
		best, high := 0, -1e9
		for i, item := range pool {
			name := artist(item)
			score := 1 - float64(at[i])/count
			if familiar[name] {
				score += 0.15
			}
			if recent[item.VideoID] {
				score -= 0.55
			}
			for _, last := range out[max(0, len(out)-3):] {
				if name != "" && artist(last) == name {
					score -= 0.55
				}
			}
			if score > high {
				best, high = i, score
			}
		}
		out = append(out, pool[best])
		pool, at = slices.Delete(pool, best, best+1), slices.Delete(at, best, best+1)
	}
	return out
}

// sameSong is how two copies of one recording are told.
func sameSong(title, artist string) string {
	return strings.ToLower(title + "\x00" + headArtist(artist))
}

// addRadio puts the best of radio's offer at the end of the queue.
func (a *App) addRadio(t library.Track, items []ytm.Item, room int, recycle bool) (added int) {
	have, titles := map[string]bool{}, map[string]bool{}
	for _, id := range a.queue {
		if q, ok := a.track(id); ok {
			have[q.Video] = true
			titles[sameSong(q.Title, q.Artist)] = true
		}
	}
	var fresh []ytm.Item
	for _, item := range items {
		key := sameSong(item.Title, item.Artist)
		if item.Kind == ytm.Song && item.VideoID != "" && !have[item.VideoID] && !titles[key] {
			have[item.VideoID], titles[key] = true, true
			fresh = append(fresh, item)
		}
	}
	familiar, recent := map[string]bool{}, map[string]bool{}
	for _, played := range a.mostPlayed(20) {
		familiar[strings.ToLower(headArtist(played.Artist))] = true
	}
	history := a.lib.History()
	for _, p := range history[max(0, len(history)-30):] {
		if played, ok := a.track(p.Track); ok {
			recent[played.Video] = true
		}
	}
	original := a.queueEntries()
	chosen := rankRadio(fresh, room, familiar, recent)
	for len(a.queue)+len(chosen) > queueCap && a.index > 0 {
		a.setQueue(a.queueEntries()[1:])
		a.index--
	}
	entries := a.queueEntries()
	for _, item := range chosen {
		if len(entries) < queueCap {
			entries = append(entries, queued{id: a.songID(item)})
			added++
		}
	}
	// The last resort of a list, never of a song chosen alone.
	if recycle && len(original) > 1 {
		var again []queued
		for _, e := range original {
			if e.id != t.ID {
				again = append(again, queued{id: e.id})
			}
		}
		again = append(again, queued{id: t.ID})
		for i := 0; len(entries) < queueCap; i++ {
			entries = append(entries, again[i%len(again)])
		}
	}
	a.setQueue(entries)
	return added
}

// addRadioNow is the Radio button: songs like this one, without replacing the
// queue.
func (a *App) addRadioNow() {
	t, ok := a.track(a.current)
	switch {
	case len(a.queue) >= queueCap:
		a.say("Queue is full (" + itoa(queueCap) + " songs)")
		return
	case !ok || t.Video == "" || !a.web():
		a.say("Radio needs an online song")
		return
	}
	seq, room := a.queueSeq, queueCap-len(a.queue)
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		like, err := a.yt.Radio(ctx, t.Video)
		a.update(func() {
			if a.queueSeq != seq || a.current != t.ID {
				return
			}
			added := 0
			if err == nil {
				added = a.addRadio(t, like, room, false)
			}
			if added == 0 {
				a.say("No radio songs found for this track")
			} else {
				a.say("Added " + songs(added) + " from radio")
			}
		})
	})
}

// carryOn is what happens after the last song: radio online, the other
// downloads offline, and otherwise the end.
func (a *App) carryOn() {
	t, ok := a.track(a.current)
	if !ok || a.quiet {
		return
	}
	if a.web() {
		a.fill(t, true)
		return
	}
	if a.origin == originDevice {
		return
	}
	// Offline, the other downloads follow, starting after this one.
	at := slices.Index(a.lists.downloads, t.ID)
	ordered := append(slices.Clone(a.lists.downloads[at+1:]), a.lists.downloads[:at+1]...)
	have := map[int]bool{}
	for _, id := range a.queue {
		have[id] = true
	}
	var others, fresh []int
	for _, id := range ordered {
		if id != t.ID {
			others = append(others, id)
			if !have[id] {
				fresh = append(fresh, id)
			}
		}
	}
	// With them all queued already, the list comes round again.
	if len(fresh) == 0 {
		fresh = others
	}
	if len(fresh) == 0 {
		return
	}
	fresh = fresh[:min(len(fresh), queueCap-1)]
	for len(a.queue)+len(fresh) > queueCap && a.index > 0 {
		a.setQueue(a.queueEntries()[1:])
		a.index--
	}
	entries := a.queueEntries()
	for _, id := range fresh {
		if len(entries) < queueCap {
			entries = append(entries, queued{id: id})
		}
	}
	a.setQueue(entries)
	if a.index+1 < len(a.queue) {
		a.playIndex(a.index + 1)
	}
}
