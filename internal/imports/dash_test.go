package imports

import (
	"testing"

	"museflow/internal/ytm"
)

// Spotify's way of naming a film's song finds the song under its own name.
func TestAFilmNamedAfterADashIsIgnored(t *testing.T) {
	for want, found := range map[string]string{
		`Sindoor Se - From "Eetha"`:  "Sindoor Se",
		`Tujhko - From “Cocktail 2”`: `Tujhko (From "Cocktail 2")`,
		`Deewaniyat (From "Ek Deewane Ki Deewaniyat") - Original Motion Picture Soundtrack`: "Deewaniyat",
	} {
		if !Same(ytm.Item{Kind: ytm.Song, Title: found, Artist: "a"}, Track{Title: want, Artists: []string{"a"}}) {
			t.Errorf("%q does not find %q", want, found)
		}
	}
	// Without quotes it is part of the name.
	if Same(ytm.Item{Kind: ytm.Song, Title: "Love", Artist: "a"}, Track{Title: "Love - From The Start", Artists: []string{"a"}}) {
		t.Error("another song was taken for it")
	}
}
