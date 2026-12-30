package imports

import (
	"context"
	"testing"

	"museflow/internal/ytm"
)

func result(id, title, artist string, seconds float64) ytm.Item {
	return ytm.Item{Kind: ytm.Song, VideoID: id, Title: title, Artist: artist, Seconds: seconds}
}

func TestHowAlikeAResultIs(t *testing.T) {
	want := Track{Title: "Night Drive", Artists: []string{"The Ferns"}, Seconds: 200}
	exact := result("a", "Night Drive", "The Ferns", 201)
	remix := result("b", "Night Drive (Remix)", "The Ferns", 201)
	cover := result("c", "Night Drive", "Somebody Else", 200)
	other := result("d", "Morning Walk", "Nobody", 90)
	if got := Score(exact, want); got < 95 {
		t.Error("the same song scores", got)
	}
	if !(Score(exact, want) > Score(remix, want) && Score(remix, want) > Score(other, want) && Score(cover, want) > Score(other, want)) {
		t.Error("out of order:", Score(exact, want), Score(remix, want), Score(cover, want), Score(other, want))
	}
	if !Likely(exact, want) || Likely(remix, want) || Likely(cover, want) || Likely(other, want) {
		t.Error("a remix or a cover must not be taken in a batch")
	}
	// Another spelling of the title with the same artist and length is safe.
	if !Likely(result("e", "Night Drive - Raat", "The Ferns, Guest", 199), want) {
		t.Error("a second name after a dash put it off")
	}
}

func TestTheNearOnesOfAnUnsureSongAreKept(t *testing.T) {
	search := func(context.Context, string) ([]ytm.Item, error) {
		return []ytm.Item{result("far", "Elsewhere", "Nobody", 90), result("live", "Night Drive (Live)", "The Ferns", 250),
			result("cover", "Night Drive", "Somebody Else", 200), result("fourth", "Night", "Other", 300)}, nil
	}
	found, err := Find(context.Background(), search, []Track{{Title: "Night Drive", Artists: []string{"The Ferns"}, Seconds: 200}}, nil)
	if err != nil || found[0].Item.VideoID != "" || len(found[0].Near) != 3 {
		t.Fatalf("got %+v %v", found, err)
	}
	if first := found[0].Near[0].VideoID; first != "cover" && first != "live" {
		t.Fatal("the nearest is not first:", first)
	}
}
