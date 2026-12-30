package app

import (
	"testing"

	"museflow/internal/ytm"
)

func TestAWholeAlbumIsDownloadedOneSongAtATime(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	ids := a.songIDs([]ytm.Item{song("d1", "One", "X"), song("d2", "Two", "X"), song("d3", "Three", "X"), song("d1", "One", "X")})
	fake.hold = make(chan struct{})
	a.downloadAll(ids)
	if len(a.downloading) != 1 || a.bulk.total != 3 {
		t.Fatalf("%d at once, of %d", len(a.downloading), a.bulk.total)
	}
	// Asked again, nothing is added twice.
	a.downloadAll(ids)
	if a.bulk.total != 3 {
		t.Fatal(a.bulk.total)
	}
	close(fake.hold)
	for range 3 {
		r.settle()
	}
	for _, video := range []string{"d1", "d2", "d3"} {
		if now, _ := a.track(a.videoIDs[video]); now.File == "" {
			t.Fatal(video, "was not downloaded")
		}
	}
	if a.bulk.total != 0 || len(a.wantsDownload(ids)) != 0 {
		t.Fatalf("still counting: %+v", a.bulk)
	}
}

func TestStoppingAWholeDownload(t *testing.T) {
	r, _, fake := onlineRig(t)
	a := r.a
	ids := a.songIDs([]ytm.Item{song("e1", "One", "X"), song("e2", "Two", "X")})
	fake.hold = make(chan struct{})
	a.downloadAll(ids)
	a.stopBulk()
	close(fake.hold)
	r.settle()
	if a.bulk.total != 0 || len(a.downloading) != 0 {
		t.Fatalf("still going: %+v %v", a.bulk, a.downloading)
	}
	if now, _ := a.track(a.videoIDs["e2"]); now.File != "" {
		t.Fatal("the second was fetched after stopping")
	}
}
