package app

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// titles are the queue's songs from the one playing on.
func titles(a *App, n int) []string {
	var out []string
	for i := a.index; i < len(a.queue) && len(out) < n; i++ {
		t, _ := a.track(a.queue[i])
		out = append(out, t.Title)
	}
	return out
}

func TestAWindowOfALongListKeepsBothSidesOfTheSong(t *testing.T) {
	for chosen, want := range map[int]int{0: 0, 25: 0, 100: 75, 199: 149} {
		if got := windowStart(200, chosen); got != want {
			t.Fatalf("chosen %d starts at %d, want %d", chosen, got, want)
		}
	}
	if windowStart(30, 20) != 0 {
		t.Fatal("a short list is whole")
	}
}

func TestASongChosenAloneIsFollowedByRadio(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.playSong(song("s1", "Alone", "Halo Park"))
	r.settle()
	if got := titles(a, 9); !slices.Equal(got, []string{"Alone", "Radio One", "Radio Two", "Radio Three"}) &&
		!(len(got) == 4 && got[0] == "Alone") {
		t.Fatalf("queue %v", got)
	}
}

func TestPlayNextComesBeforeAddedAndAddedBeforeTheList(t *testing.T) {
	a, _ := fixtureApp(t, "")
	ids := a.lists.all
	a.playList(ids[:3], 0)
	a.setQueue(a.queueEntries()[:3])
	a.playNext(ids[3])
	a.enqueue(ids[4])
	a.enqueue(ids[5])
	a.playNext(ids[6])
	want := []int{ids[0], ids[6], ids[3], ids[4], ids[5], ids[1], ids[2]}
	if !slices.Equal(a.queue, want) {
		t.Fatalf("queue %v, want %v", a.queue, want)
	}
}

func TestAFullQueueStillTakesASong(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	if len(a.queue) != queueCap {
		t.Fatalf("songs on this PC must fill the queue, got %d", len(a.queue))
	}
	current := a.current
	a.playNext(a.lists.all[5])
	a.enqueue(a.lists.all[6])
	if len(a.queue) != queueCap || a.current != current || a.queue[a.index] != current ||
		a.queue[a.index+1] != a.lists.all[5] || a.queue[a.index+2] != a.lists.all[6] {
		t.Fatalf("queue of %d: %v", len(a.queue), a.queue[:4])
	}
}

func TestShuffleCanBeTakenBack(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 3)
	a.setQueue(a.queueEntries()[:len(a.lists.all)])
	before, current := slices.Clone(a.queue), a.current
	a.toggleShuffle()
	if a.index != 0 || a.queue[0] != current || len(a.queue) != len(before) {
		t.Fatalf("shuffled %v at %d", a.queue, a.index)
	}
	a.enqueue(a.lists.all[0])
	a.toggleShuffle()
	if a.queue[a.index] != current || len(a.queue) != len(before)+1 {
		t.Fatalf("back to %v at %d", a.queue, a.index)
	}
	if i := slices.Index(before, current); a.index != i || !slices.Equal(a.queue[:i+1], before[:i+1]) {
		t.Fatalf("order %v was %v", a.queue, before)
	}
}

func TestShuffleSpreadsAnArtistOut(t *testing.T) {
	var entries []queued
	for i := range 20 {
		entries = append(entries, queued{id: i})
	}
	for range 50 {
		out := balanced(entries, func(e queued) string { return []string{"a", "b"}[e.id%2] })
		run, longest := 0, 0
		for i, e := range out {
			if i == 0 || e.id%2 != out[i-1].id%2 {
				run = 0
			}
			run++
			longest = max(longest, run)
		}
		if len(out) != 20 || longest > 3 {
			t.Fatalf("%d songs, %d by one artist running", len(out), longest)
		}
	}
}

func TestClearingAndRemovingCanBeUndone(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.playList(a.lists.all, 2)
	before, index := slices.Clone(a.queue), a.index
	a.removeQueued(index + 2)
	a.undoQueue()
	if !slices.Equal(a.queue, before) {
		t.Fatal("removing was not undone")
	}
	a.clearUpcoming()
	if len(a.queue) != 1 || !a.quiet {
		t.Fatalf("clear left %d", len(a.queue))
	}
	a.undoQueue()
	if !slices.Equal(a.queue, before) || a.index != index || a.quiet {
		t.Fatalf("clearing was not undone: %d at %d", len(a.queue), a.index)
	}
}

func TestPreviousGoesToTheSongBefore(t *testing.T) {
	a, player := fixtureApp(t, "")
	a.playList(a.lists.all, 3)
	player.at = 90 * time.Second
	a.previous()
	if a.index != 2 {
		t.Fatalf("at %d", a.index)
	}
}

func TestTheEndBringsRadioUnlessTheQueueWasCleared(t *testing.T) {
	r, player, _ := onlineRig(t)
	a := r.a
	a.playSong(song("s2", "Last One", "Halo Park"))
	r.settle()
	a.clearUpcoming()
	player.done = true
	a.tick()
	player.done = false
	r.settle()
	if len(a.queue) != 1 || player.Playing() {
		t.Fatalf("a cleared queue must end: %d songs", len(a.queue))
	}
	// Asking for the next song asks for more.
	a.next(false)
	r.settle()
	if len(a.queue) < 2 || a.index != 1 || !player.Playing() {
		t.Fatalf("at %d of %d", a.index, len(a.queue))
	}
}

func TestASongThatWillNotPlayIsPassedOver(t *testing.T) {
	a, player := fixtureApp(t, "")
	a.playList(a.lists.all, 0)
	player.done, player.fault = true, errors.New("the file is damaged")
	a.tick()
	if a.index != 1 || a.failures != 1 {
		t.Fatalf("at %d after %d failures", a.index, a.failures)
	}
}

func TestTheQueueComesBackAfterARestart(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.playSong(song("s3", "Kept", "Halo Park"))
	r.settle()
	a.toggleShuffle()
	a.cycleRepeat()
	a.remember()
	want := titles(a, queueCap)
	again := newApp(a.lib, a.art, &silent{})
	if got := titles(again, queueCap); !slices.Equal(got, want) || !again.shuffle || again.repeat != repeatAll || len(again.before) != len(a.before) {
		t.Fatalf("came back as %v, want %v", got, want)
	}
}

func TestALengthNotGivenIsLearntFromTheStream(t *testing.T) {
	r, player, _ := onlineRig(t)
	a := r.a
	item := song("s4", "Unmeasured", "Halo Park")
	item.Seconds = 0
	a.playSong(item)
	r.settle()
	if got := r.current().Seconds; got != 200 {
		t.Fatalf("length %v", got)
	}
	// One fetched ahead of time has its length too.
	other := song("s5", "Fetched Ahead", "Halo Park")
	other.Seconds = 0
	id := a.songID(other)
	stream, err := a.yt.Stream(t.Context(), "s5")
	if err != nil {
		t.Fatal(err)
	}
	a.streams["s5"] = stream
	a.playList([]int{id}, 0)
	if got := r.current().Seconds; got != 200 || !player.Playing() {
		t.Fatalf("length %v", got)
	}
	if lengthText(0) != "–:––" || lengthText(65) != "1:05" {
		t.Fatal("an unknown length must not read as zero")
	}
}
