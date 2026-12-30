package lyrics

// Different sources time different recordings of a song: a single, a video
// with an opening, a remix. A source that times the very video being played
// shows how far off the others are, and they are moved to fit. Without one,
// the times most sources agree on are believed.

import (
	"math"
	"slices"
	"strings"
)

const (
	// near is how close two times of one line must be to agree, in seconds.
	near = 0.6
	// So many lines, and this share of them, must agree on how far apart two
	// sets of words are before they are believed to be one song.
	matchedLines = 4
	matchedShare = 0.3
)

// sounds is a line reduced to what two sources would share, whichever alphabet
// each wrote it in.
func sounds(line string) string {
	for _, write := range []func(string) string{Hinglish, Indic, SoundOut} {
		if out := write(line); out != "" {
			line = out
			break
		}
	}
	return letters(line)
}

func sameLine(a, b string) bool {
	if a == b {
		return true
	}
	// One source may break a line where the other goes on.
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	return len([]rune(short)) >= 10 && strings.HasPrefix(long, short)
}

// offset is how many seconds later than the reference a set of words is timed,
// when enough of their lines say the same.
func offset(reference, words Lyrics) (seconds float64, ok bool) {
	type timed struct {
		at    float64
		sound string
	}
	list := func(l Lyrics) (out []timed) {
		for _, line := range l.Lines {
			if s := sounds(line.Text); len([]rune(s)) >= 3 {
				out = append(out, timed{line.At, s})
			}
		}
		return out
	}
	from, to := list(reference), list(words)
	// Every pair of like lines proposes a difference; choruses propose wrong
	// ones too, but the right one is proposed by nearly every line.
	var proposed []float64
	same := make([][]float64, len(from))
	for i, a := range from {
		for _, b := range to {
			if sameLine(a.sound, b.sound) {
				same[i] = append(same[i], b.at-a.at)
				proposed = append(proposed, b.at-a.at)
			}
		}
	}
	best, bestLines, bestSum := 0.0, 0, 0.0
	for _, candidate := range proposed {
		lines, sum := 0, 0.0
		for _, differences := range same {
			i := slices.IndexFunc(differences, func(d float64) bool { return math.Abs(d-candidate) <= near })
			if i >= 0 {
				lines++
				sum += differences[i]
			}
		}
		// Of two that fit as many lines, the smaller correction.
		if lines > bestLines || lines == bestLines && math.Abs(candidate) < math.Abs(best) {
			best, bestLines, bestSum = candidate, lines, sum
		}
	}
	if bestLines < matchedLines || float64(bestLines) < matchedShare*float64(min(len(from), len(to))) {
		return 0, false
	}
	return bestSum / float64(bestLines), true
}

// moved times words so many seconds sooner.
func moved(l Lyrics, sooner float64) Lyrics {
	out := Lyrics{Synced: l.Synced, Lines: slices.Clone(l.Lines)}
	for i := range out.Lines {
		line := &out.Lines[i]
		line.At = max(0, line.At-sooner)
		line.Words = slices.Clone(line.Words)
		for j := range line.Words {
			w := &line.Words[j]
			w.At, w.End = max(0, w.At-sooner), max(0, w.End-sooner)
		}
	}
	return out
}

// reply is what one source said, and where it stands in the order of
// preference.
type reply struct {
	at    int
	words Lyrics
	from  string
	// exact says its times are of the very video asked about.
	exact bool
}

// preferred orders two answers when nothing tells their times apart.
func preferred(a, b reply) bool {
	if x, y := a.words.rank(), b.words.rank(); x != y {
		return x > y
	}
	return a.at < b.at
}

// choose takes the answer to show, with its times put right where that can be
// told.
func choose(replies []reply) (Lyrics, string) {
	if len(replies) == 0 {
		return Lyrics{}, ""
	}
	slices.SortStableFunc(replies, func(a, b reply) int {
		if preferred(a, b) {
			return -1
		}
		return 1
	})
	// The very video's own times settle it.
	if i := slices.IndexFunc(replies, func(r reply) bool { return r.exact && r.words.Synced }); i >= 0 {
		reference := replies[i]
		var chosen *reply
		var shift float64
		for k := range replies {
			r := &replies[k]
			if r.exact || !r.words.Timed() {
				continue // only timed words add anything to the reference
			}
			by, ok := offset(reference.words, r.words)
			// The one needing the least moving is most likely this recording.
			if ok && (chosen == nil || math.Abs(by) < math.Abs(shift)-near) {
				chosen, shift = r, by
			}
		}
		if chosen == nil {
			return reference.words, reference.from
		}
		return moved(chosen.words, shift), chosen.from
	}
	// Otherwise the times the most sources agree on.
	best, agreeing := 0, 0
	for i, r := range replies {
		if !r.words.Synced {
			continue
		}
		n := 0
		for k, other := range replies {
			if i != k && other.words.Synced && other.from != r.from {
				if by, ok := offset(other.words, r.words); ok && math.Abs(by) <= near {
					n++
				}
			}
		}
		if n > agreeing {
			best, agreeing = i, n
		}
	}
	return replies[best].words, replies[best].from
}
