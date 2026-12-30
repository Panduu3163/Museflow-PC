package app

import (
	"testing"

	"museflow/internal/lyrics"
)

func TestTheSungWordFillsLetterByLetter(t *testing.T) {
	words := []lyrics.Word{{At: 0, End: 1, Text: "Oh "}, {At: 1, End: 3, Text: "love "}, {At: 3, End: 4, Text: "प्यार"}}
	dim, bright := white.Alpha(0.35), white
	at := func(position float64) []uint8 {
		var out []uint8
		for _, span := range sweep(words, position, 28, dim, bright, white, white) {
			out = append(out, span.Color.A)
		}
		return out
	}
	// Half way through "love" its first letters are lit and its last are not;
	// the words before are lit and the one after waits.
	got := at(2)
	if len(got) != 7 || got[0] != bright.A || got[1] != bright.A || got[2] != bright.A || got[4] != dim.A || got[6] != dim.A {
		t.Fatal(got)
	}
	// A script whose letters join is lit whole, never cut apart.
	whole := sweep(words, 3.5, 28, dim, bright, white, white)
	if whole[len(whole)-1].Text != "प्यार" {
		t.Fatal("a joined word was cut", whole[len(whole)-1].Text)
	}
	// Only a long note swells.
	if longGlow(words[1], 2) == 0 || longGlow(words[1], 3.5) != 0 || longGlow(lyrics.Word{At: 0, End: 0.4}, 0.2) != 0 {
		t.Fatal("the long note's glow is wrong")
	}
}
