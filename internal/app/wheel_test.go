package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"museflow/internal/ytm"
)

// singer is an artist page: a few songs, then rows of cards.
type singer struct{ *catalogue }

func (s singer) Open(context.Context, string) (ytm.Page, error) {
	page := ytm.Page{Title: "Singer", Sections: []ytm.Section{{Title: "Top songs", Items: []ytm.Item{
		song("t1", "One", "Singer"), song("t2", "Two", "Singer"), song("t3", "Three", "Singer")}}}}
	for _, name := range []string{"Albums", "Singles", "Videos", "Featured on", "Fans might also like"} {
		row := ytm.Section{Title: name}
		for i := range 8 {
			row.Items = append(row.Items, ytm.Item{Kind: ytm.Album, BrowseID: "MPRE" + name + itoa(i), Title: name + " " + itoa(i)})
		}
		page.Sections = append(page.Sections, row)
	}
	return page, nil
}

// The wheel turns the page wherever the pointer is, over a row of cards too.
func TestTheWheelMovesAnArtistPageFromOverACardRow(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.yt = singer{&catalogue{}}
	a.spawn = func(fn func()) { fn() }
	tt := ui.NewTester(a.view, 1280, 820)
	a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: "UCsinger", Title: "Singer"})
	a.work.Wait()
	frames(tt, 0)
	tt.Frame()
	card, ok := tt.Find("Albums 1")
	if !ok {
		t.Fatal("no card row on screen", tt.Texts())
	}
	tt.Wheel(card.X+card.W/2, card.Y+card.H/2, 0, 120)
	for range 40 {
		tt.Advance(20e6)
		tt.Frame()
	}
	after, ok := tt.Find("Albums 1")
	if ok && after.Y > card.Y-60 {
		t.Fatalf("the page stayed put: the card was at %v and is at %v", card.Y, after.Y)
	}
}

// And on Home, which is scrolled another way.
func TestTheWheelMovesHomeFromOverACardRow(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	frames(tt, 0)
	tt.Frame()
	before := a.scrollFor(pageHome).Y
	cover, ok := tt.Find("Previous cover")
	if !ok {
		t.Fatal("no large covers", tt.Texts())
	}
	tt.Wheel(cover.X+200, cover.Y, 0, 120)
	for range 40 {
		tt.Advance(20e6)
		tt.Frame()
	}
	if a.scrollFor(pageHome).Y < before+60 {
		t.Fatalf("Home went from %v to %v", before, a.scrollFor(pageHome).Y)
	}
}
