package app

import (
	"testing"

	"museflow/internal/assets"
)

func TestEveryCardHasItsPicture(t *testing.T) {
	a, _ := fixtureApp(t, "")
	for name, art := range categoryCards {
		if _, err := assets.Cards.ReadFile("cards/" + art.picture + ".webp"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if a.cardBitmap(art.picture) == nil {
			t.Errorf("%s: the picture does not decode", name)
		}
	}
	for title, picture := range map[string]string{"Workout": "workout", "Feel good": "feelgood", "Relax": "chill",
		"Bangla songs": "bengali", "Something new": "fresh", "Whatever": "hits"} {
		if got := artworkFor(title).picture; got != picture {
			t.Errorf("%s: %s", title, got)
		}
	}
}
