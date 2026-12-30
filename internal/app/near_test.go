package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"museflow/internal/ytm"
)

// deep is an artist page with far more rows than a window holds.
type deep struct{ *catalogue }

func (deep) Open(context.Context, string) (ytm.Page, error) {
	page := ytm.Page{Title: "Deep"}
	for n := range 12 {
		row := ytm.Section{Title: "Row " + itoa(n)}
		for i := range 30 {
			row.Items = append(row.Items, ytm.Item{Kind: ytm.Album, BrowseID: "MPRE" + itoa(n) + "x" + itoa(i), Title: "Card " + itoa(n) + " " + itoa(i)})
		}
		page.Sections = append(page.Sections, row)
	}
	return page, nil
}

// Cards far off only hold their room; they must be there once in sight.
func TestCardsSkippedOffScreenAreThereWhenReached(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.yt = deep{&catalogue{}}
	a.spawn = func(fn func()) { fn() }
	tt := ui.NewTester(a.view, 1280, 820)
	a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: "UCdeep", Title: "Deep"})
	a.work.Wait()
	frames(tt, 500e6)
	if tt.HasText("Card 0 19") {
		t.Fatal("a card far to the side is still built")
	}
	// Along the row.
	for range 8 {
		if _, ok := tt.Find("Later in Row 0"); ok {
			_ = tt.Click("Later in Row 0")
		}
		frames(tt, 500e6)
	}
	if !tt.HasText("Card 0 19") {
		t.Fatal("the end of the row did not appear", tt.Texts())
	}
	// And down the page.
	for range 40 {
		tt.Wheel(640, 400, 0, 400)
		frames(tt, 150e6)
	}
	frames(tt, 500e6)
	if !tt.HasText("Card 11 0") {
		t.Fatal("the bottom row's cards did not appear", tt.Texts())
	}
}
