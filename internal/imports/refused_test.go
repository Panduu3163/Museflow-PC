package imports

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"museflow/internal/ytm"
)

func songsNamed(n int) []Track {
	var out []Track
	for i := range n {
		out = append(out, Track{Title: fmt.Sprint("Song ", i), Artists: []string{"Singer"}})
	}
	return out
}

func TestARefusalStopsTheSearching(t *testing.T) {
	var asked atomic.Int32
	_, err := Find(context.Background(), func(context.Context, string) ([]ytm.Item, error) {
		asked.Add(1)
		return nil, fmt.Errorf("%w (HTTP 403)", ytm.ErrRefused)
	}, songsNamed(60), nil)
	if !errors.Is(err, ytm.ErrRefused) {
		t.Fatal(err)
	}
	// Those already on their way may arrive; no more are sent.
	if n := asked.Load(); n > 2*workers {
		t.Fatalf("%d searches went out after it was refused", n)
	}
}

func TestAFailedSearchIsNotCalledNotFound(t *testing.T) {
	down := errors.New("no connection")
	// Too few to reach five failures, and every one failed.
	if _, err := Find(context.Background(), func(context.Context, string) ([]ytm.Item, error) { return nil, down },
		songsNamed(3), nil); !errors.Is(err, down) {
		t.Fatal("a short list that could not be searched at all gave", err)
	}
	found, err := Find(context.Background(), func(_ context.Context, query string) ([]ytm.Item, error) {
		if query == "Song 1 Singer" {
			return nil, down
		}
		return nil, nil
	}, songsNamed(3), nil)
	if err != nil || found[0].Unasked || !found[1].Unasked || found[2].Unasked {
		t.Fatalf("%+v %v", found, err)
	}
}
