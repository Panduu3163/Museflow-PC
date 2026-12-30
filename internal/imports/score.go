package imports

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"museflow/internal/ytm"
)

// How alike a search result is to the song wanted, out of 100, as the Android
// app rates it: 42 for the title, 33 for the artist, 16 for the length, a few
// for the album, less 22 when one is a live, a remix or the like and the other
// is not.

var (
	bracketed = regexp.MustCompile(`[(\[][^)\]]*[)\]]`)
	noise     = regexp.MustCompile(`\b(?:remaster(?:ed)?(?:\s+\d{4})?|radio\s+edit|explicit|clean|deluxe(?:\s+edition)?|feat\.?|ft\.?|featuring|with|official\s+(?:music\s+)?video|audio|lyric\s+video|mono|stereo)\b`)
	versions  = []string{"live", "remix", "karaoke", "cover", "sped up", "slowed", "reverb", "nightcore", "8d", "instrumental",
		"acoustic", "tribute", "piano", "lofi", "lo-fi", "tiktok", "originally performed", "music box", "lullaby", "workout", "mashup"}
)

// words lower-cases a name and drops its accents, brackets and punctuation.
func words(s string, dropNoise bool) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsMark(r) {
			return -1
		}
		return r
	}, norm.NFKD.String(s))
	s = bracketed.ReplaceAllString(strings.ToLower(s), " ")
	if dropNoise {
		s = noise.ReplaceAllString(s, " ")
	}
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

// closeness is how few edits turn one into the other, 1 for the same.
func closeness(a, b string) float64 {
	x, y := []rune(a), []rune(b)
	if len(x) == 0 || len(y) == 0 {
		if len(x) == len(y) {
			return 1
		}
		return 0
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		corner := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			above := row[j]
			if x[i-1] != y[j-1] {
				corner++
			}
			row[j] = min(corner, above+1, row[j-1]+1)
			corner = above
		}
	}
	return 1 - float64(row[len(y)])/float64(max(len(x), len(y)))
}

// inCommon is the part of the two names' words that both have.
func inCommon(a, b string) float64 {
	one, two := map[string]bool{}, map[string]bool{}
	for _, w := range strings.Fields(a) {
		one[w] = true
	}
	for _, w := range strings.Fields(b) {
		two[w] = true
	}
	if len(one) == 0 || len(two) == 0 {
		if len(one) == len(two) {
			return 1
		}
		return 0
	}
	both := 0
	for w := range one {
		if two[w] {
			both++
		}
	}
	return float64(both) / float64(len(one)+len(two)-both)
}

// sameCore says the titles agree before any second name after a dash, and the
// recordings are as long.
func sameCore(found ytm.Item, want Track) bool {
	core := func(title string) string {
		title, _, _ = strings.Cut(songName(title), " - ")
		title, _, _ = strings.Cut(title, " | ")
		return words(title, true)
	}
	a := core(want.Title)
	return want.Seconds > 0 && found.Seconds > 0 && len([]rune(a)) >= 2 && a == core(found.Title) && math.Abs(found.Seconds-want.Seconds) <= 10
}

func otherVersion(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return slices.ContainsFunc(versions, func(v string) bool { return strings.Contains(a, v) != strings.Contains(b, v) })
}

func titleLikeness(found ytm.Item, want Track) float64 {
	title := songName(want.Title)
	stripped, theirs := cmp.Or(words(title, true), words(title, false)), cmp.Or(words(found.Title, true), words(found.Title, false))
	best := max(closeness(words(title, false), words(found.Title, false)), closeness(stripped, theirs), inCommon(stripped, theirs))
	if sameCore(found, want) {
		best = 1
	}
	return best
}

// Score rates a search result against the song wanted, 0 to 100.
func Score(found ytm.Item, want Track) int {
	score := titleLikeness(found, want) * 42
	wanted, got := words(strings.Join(want.Artists, ", "), false), words(found.Artist, false)
	switch {
	case wanted == "":
		score += 18
	case got != "":
		contains := 0.0
		if strings.Contains(got, wanted) || strings.Contains(wanted, got) {
			contains = 0.85
		}
		score += max(inCommon(wanted, got), closeness(wanted, got), contains) * 33
	}
	switch gap := math.Abs(found.Seconds - want.Seconds); {
	case want.Seconds <= 0 || found.Seconds <= 0:
		score += 8
	case gap <= 3:
		score += 16
	case gap <= 8:
		score += 11
	case gap <= 15:
		score += 5
	case gap <= 30:
		score -= 4
	default:
		score -= 16
	}
	if a, b := words(want.Album, false), words(found.Album, false); a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a)) {
		score += 5
	}
	// The catalogue's own audio tracks, which a song search gives.
	score += 6
	if otherVersion(want.Title, found.Title) {
		score -= 22
	}
	return max(0, min(100, int(score)))
}

// Likely says a result is safe to take in a batch: the same artist, the same
// version and much the same length. A cover by somebody else never is, however
// alike its title.
func Likely(found ytm.Item, want Track) bool {
	wanted, got := words(strings.Join(want.Artists, ", "), false), words(found.Artist, false)
	if wanted == "" || got == "" {
		return false
	}
	same := wanted == got || inCommon(wanted, got) >= 0.6 || slices.ContainsFunc(want.Artists, func(a string) bool {
		a = words(a, false)
		return len(a) >= 3 && strings.Contains(" "+got+" ", " "+a+" ")
	})
	if !same || otherVersion(want.Title, found.Title) {
		return false
	}
	if want.Seconds > 0 && found.Seconds > 0 && math.Abs(found.Seconds-want.Seconds) > 10 {
		return false
	}
	return titleLikeness(found, want) >= 0.6
}

// nearMatches are how many results are kept to choose from.
const nearMatches = 3

// near are the results closest to the song wanted, the closest first.
func near(found []ytm.Item, want Track) []ytm.Item {
	var out []ytm.Item
	for _, item := range found {
		if item.Kind == ytm.Song && item.VideoID != "" && !slices.ContainsFunc(out, func(o ytm.Item) bool { return o.VideoID == item.VideoID }) {
			out = append(out, item)
		}
	}
	slices.SortStableFunc(out, func(x, y ytm.Item) int { return cmp.Compare(Score(y, want), Score(x, want)) })
	return out[:min(nearMatches, len(out))]
}

// Key names a wanted song, so that what was decided about it is remembered.
func Key(t Track) string {
	return plain(t.Title) + "|" + plain(strings.Join(t.Artists, ","))
}
