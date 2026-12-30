package player

import (
	"os/exec"
	"testing"
	"time"
)

// The song made ready takes over as the one before it ends, with no more than a
// few milliseconds between, and asking to play it does not start it again.
func TestTheNextSongFollowsWithoutAGap(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	first, second := tone(t, ffmpeg, "1"), tone(t, ffmpeg, "3")
	p := New(ffmpeg)
	p.SetVolume(0)
	if err := p.Play(first, 0, false); err != nil {
		t.Skipf("no sound output: %v", err)
	}
	defer p.Stop()
	if err := p.Preload(second); err != nil {
		t.Fatal(err)
	}
	// The end of the first, seen as closely as this can look.
	var lastBefore time.Time
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.Lock()
		handed, path := p.handed, p.session.path
		p.mu.Unlock()
		if handed {
			if path != second {
				t.Fatal("handed to", path)
			}
			break
		}
		lastBefore = time.Now()
		if time.Now().After(deadline) {
			t.Fatal("the next song never took over")
		}
		time.Sleep(2 * time.Millisecond)
	}
	gap := time.Since(lastBefore)
	t.Log("took over within", gap)
	if gap > 100*time.Millisecond {
		t.Fatalf("took %v to take over", gap)
	}
	time.Sleep(400 * time.Millisecond)
	if done, err := p.Ended(); !done || err != nil {
		t.Fatal("the end was not reported:", done, err)
	}
	at := p.Position()
	if at < 200*time.Millisecond {
		t.Fatalf("the second had not got going: %v", at)
	}
	if err := p.Play(second, 0, false); err != nil {
		t.Fatal(err)
	}
	if now := p.Position(); now < at {
		t.Fatalf("started again: %v after %v", now, at)
	}
	if done, _ := p.Ended(); done {
		t.Fatal("still reporting an end")
	}
	// A song made ready and then not wanted is dropped.
	if err := p.Preload(first); err != nil {
		t.Fatal(err)
	}
	if err := p.Preload(""); err != nil || p.next != nil {
		t.Fatal("kept:", err)
	}
}
