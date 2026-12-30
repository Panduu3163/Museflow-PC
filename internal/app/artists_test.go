package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

func TestEachArtistHasALink(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	track := func(video, artist string, credits ...library.Credit) int {
		path := "ytm:" + video
		if video == "" {
			path = "C:\\music\\" + artist + ".mp3"
		}
		a.lib.Put(library.Track{Path: path, Video: video, Title: "Song of " + artist, Artist: artist, ArtistID: "UCfirst", Artists: credits, Seconds: 100})
		a.changed()
		r.settle()
		for _, t := range a.lib.Tracks() {
			if t.Path == path {
				return t.ID
			}
		}
		t.Fatal("not added")
		return 0
	}
	// Listed with the song: each name opens its own page.
	id := track("aaaaaaaaaaa", "Howell, JVKE", library.Credit{Name: "Howell", ID: "UChowell"}, library.Credit{Name: "JVKE", ID: "UCjvke"})
	a.playFrom([]int{id}, id)
	r.settle()
	click(t, r.tt, "Go to JVKE")
	r.settle()
	if a.page != pageWeb || a.pages[len(a.pages)-1].item.BrowseID != "UCjvke" {
		t.Fatal("JVKE's page was not opened")
	}
	// Files on this PC: a name opens that artist's songs, whoever else sings.
	first := track("", "Asha, Kishore")
	track("", "Kishore")
	a.navigate(pageLibrary)
	a.playFrom([]int{first}, first)
	r.settle()
	click(t, r.tt, "Go to Kishore")
	r.settle()
	if a.filter == nil || a.filter.name != "Kishore" || len(a.filter.ids) != 2 {
		t.Fatalf("got %+v", a.filter)
	}
}

func TestManyArtistsAreCountedWhereRoomIsShort(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.lib.Put(library.Track{Path: "many.mp3", Title: "Crowd", Artist: "Arijit Singh, Armaan Khan, Shashwat Sachdev, Irshad Kamil", Seconds: 100})
	a.refresh()
	var id int
	for _, track := range a.lib.Tracks() {
		if track.Title == "Crowd" {
			id = track.ID
		}
	}
	tt := ui.NewTester(a.view, 1280, 820)
	a.playFrom([]int{id}, id)
	frames(tt, time.Second)
	if !tt.HasText("Go to Arijit Singh") || !tt.HasText("+3") || tt.HasText("Go to Irshad Kamil") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "3 more artists")
	if err := tt.ChooseMenuItem("Irshad Kamil"); err != nil {
		t.Fatal(err, tt.Menu())
	}
}
