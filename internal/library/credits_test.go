package library

import (
	"slices"
	"testing"
)

func TestArtistLinesAreSplitIntoNames(t *testing.T) {
	for line, want := range map[string][]string{
		"John Michael Howell, JVKE, ZVC":      {"John Michael Howell", "JVKE", "ZVC"},
		"Abhijeet Srivastava, Shayra Apoorva": {"Abhijeet Srivastava", "Shayra Apoorva"},
		"A, B & C":                            {"A", "B", "C"},
		"Arijit Singh feat. Shreya Ghoshal":   {"Arijit Singh", "Shreya Ghoshal"},
		"Tyler, The Creator":                  {"Tyler, The Creator"},
		"One":                                 {"One"},
	} {
		if got := Names(line); !slices.Equal(got, want) {
			t.Errorf("%q: got %q", line, got)
		}
	}
	// A song that came with its artists is not guessed at.
	whole := Track{Artist: "Earth, Wind & Fire", Artists: []Credit{{Name: "Earth, Wind & Fire", ID: "UC1"}}}
	if got := whole.Credits(); len(got) != 1 || got[0].ID != "UC1" {
		t.Error(got)
	}
}
