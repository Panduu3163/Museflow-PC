package imports

import (
	"testing"

	"museflow/internal/ytm"
)

func TestSpotifysFilmEndingsAreIgnored(t *testing.T) {
	for title, want := range map[string]string{
		`Kesariya - From "Brahmastra"`:                             "Kesariya",
		`Kesariya - From “Brahmastra”`:                             "Kesariya",
		`Naatu - From 'RRR'`:                                       "Naatu",
		`Tum Se - From "Teri Baaton Mein Aisa Uljha Jiya"`:         "Tum Se",
		`Jhoome - from "Don't Stop"`:                               "Jhoome",
		`Apna - Original Motion Picture Soundtrack`:                "Apna",
		`Apna - From "Dunki" - Original Motion Picture Soundtrack`: "Apna",
		`Love - From The Start`:                                    "Love - From The Start",
		`Song - Acoustic`:                                          "Song - Acoustic",
	} {
		if got := songName(title); got != want {
			t.Errorf("%s became %q", title, got)
		}
	}
	want := Track{Title: `Kesariya - From "Brahmastra"`, Artists: []string{"Arijit Singh"}}
	if !Same(ytm.Item{Kind: ytm.Song, Title: "Kesariya", Artist: "Arijit Singh"}, want) {
		t.Fatal("the film's ending kept the song from matching")
	}
}
