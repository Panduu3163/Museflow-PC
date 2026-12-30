package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"museflow/internal/ytm"
)

// turned answers a search for "Certain", and fails the others as told.
type turned struct {
	*catalogue
	with error
}

func (t turned) Search(_ context.Context, query string, _ ytm.Filter) ([]ytm.Section, error) {
	if strings.HasPrefix(query, "Certain") {
		it := song("c1", "Certain", "Ferns")
		it.Seconds = 200
		return []ytm.Section{{Items: []ytm.Item{it}}}, nil
	}
	return nil, t.with
}

func TestAnImportTurnedAwaySaysSoAndChangesNothing(t *testing.T) {
	a, _ := imported(t)
	a.lib.ImportPlaylist("Road", "csv:road", a.lists.all[:3])
	a.yt = turned{&catalogue{}, fmt.Errorf("%w (HTTP 403)", ytm.ErrRefused)}
	fetchList(t, a, wanted())
	if !strings.Contains(a.message, "turning this PC away") || len(a.review.waiting()) != 0 {
		t.Fatalf("said %q, %d waiting", a.message, len(a.review.waiting()))
	}
	for _, p := range a.lib.Playlists() {
		if p.Source == "csv:road" && len(p.Tracks) != 3 {
			t.Fatal("the playlist was changed", len(p.Tracks))
		}
	}
}

func TestAnImportCountsWhatItCouldNotSearchFor(t *testing.T) {
	a, _ := imported(t)
	a.yt = turned{&catalogue{}, errors.New("the line dropped")}
	fetchList(t, a, wanted())
	// One added; the three whose search failed are neither lost nor listed
	// where they could be skipped for good.
	if !strings.Contains(a.message, "3 songs could not be searched for; import again to get them") || len(a.review.waiting()) != 0 {
		t.Fatalf("said %q, %d waiting", a.message, len(a.review.waiting()))
	}
}
