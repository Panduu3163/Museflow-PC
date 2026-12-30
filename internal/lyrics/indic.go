package lyrics

// Punjabi, Gujarati, Odia, Tamil, Telugu, Kannada and Malayalam written in
// English letters the way their speakers type them, with no internet. Unicode
// lays these alphabets out alike, so a letter's place in its block says which
// sound it is; each language then has its own habits.

import (
	"regexp"
	"strings"
)

// Where each alphabet starts.
const (
	gurmukhi  = 0x0A00
	gujarati  = 0x0A80
	odia      = 0x0B00
	tamil     = 0x0B80
	telugu    = 0x0C00
	kannada   = 0x0C80
	malayalam = 0x0D00
)

var indicRun = regexp.MustCompile(`[\x{0A00}-\x{0D7F}\x{200C}\x{200D}]+`)

func isIndic(r rune) bool { return r >= 0x0A00 && r <= 0x0D7F }

// Indic writes a line of one of those alphabets in English letters. It returns
// "" for a line that has none of them.
func Indic(line string) string {
	if !strings.ContainsFunc(line, isIndic) {
		return ""
	}
	out := indicRun.ReplaceAllStringFunc(line, indicWord)
	return capital(strings.TrimSpace(strings.NewReplacer("।", ".", "॥", ".").Replace(out)))
}

// The consonants, by their place in the block.
var indicConsonants = map[rune]string{
	0x15: "k", 0x16: "kh", 0x17: "g", 0x18: "gh", 0x19: "ng",
	0x1A: "ch", 0x1B: "chh", 0x1C: "j", 0x1D: "jh", 0x1E: "nj",
	0x1F: "t", 0x20: "th", 0x21: "d", 0x22: "dh", 0x23: "n",
	0x24: "th", 0x25: "th", 0x26: "d", 0x27: "dh", 0x28: "n", 0x29: "n",
	0x2A: "p", 0x2B: "ph", 0x2C: "b", 0x2D: "bh", 0x2E: "m",
	0x2F: "y", 0x30: "r", 0x31: "r", 0x32: "l", 0x33: "l", 0x34: "zh", 0x35: "v",
	0x36: "sh", 0x37: "sh", 0x38: "s", 0x39: "h",
}

var indicVowels = map[rune]string{
	0x05: "a", 0x06: "aa", 0x07: "i", 0x08: "ee", 0x09: "u", 0x0A: "oo", 0x0B: "ru",
	0x0D: "e", 0x0E: "e", 0x0F: "e", 0x10: "ai", 0x11: "o", 0x12: "o", 0x13: "o", 0x14: "au",
}

var indicSigns = map[rune]string{
	0x3E: "aa", 0x3F: "i", 0x40: "ee", 0x41: "u", 0x42: "oo", 0x43: "ru",
	0x45: "e", 0x46: "e", 0x47: "e", 0x48: "ai", 0x49: "o", 0x4A: "o", 0x4B: "o", 0x4C: "au", 0x57: "au",
}

// Malayalam's consonants that end a syllable by themselves.
var chillu = map[rune]string{0x7A: "n", 0x7B: "n", 0x7C: "r", 0x7D: "l", 0x7E: "l", 0x7F: "k"}

type unit struct {
	// letter is the consonant's place, or 0 for a bare vowel.
	letter      rune
	onset       string
	vowel, coda string
	// inherent is the unwritten "a"; joined follows the one before with no
	// vowel between; double is Punjabi's addak; chill cannot take a vowel.
	inherent, joined, double, chill bool
}

func indicWord(word string) string {
	var units []unit
	var block rune
	join, double := false, false
	runes := []rune(word)
	for i, r := range runes {
		if !isIndic(r) {
			continue // the joiners change shape, not sound
		}
		block = r &^ 0x7F
		at := r - block
		var last *unit
		if len(units) > 0 {
			last = &units[len(units)-1]
		}
		switch {
		case block == malayalam && chillu[at] != "":
			units = append(units, unit{letter: at, onset: chillu[at], joined: join, chill: true})
			join = false
		case indicConsonants[at] != "" || block == gurmukhi && at == 0x5C:
			sound := indicConsonants[at]
			if block == gurmukhi && at == 0x5C {
				sound = "r"
			}
			units = append(units, unit{letter: at, onset: sound, vowel: "a", inherent: true, joined: join, double: double})
			join, double = false, false
		case block == gurmukhi && (at == 0x72 || at == 0x73):
			units = append(units, unit{}) // carries the vowel sign that follows
		case indicVowels[at] != "":
			units = append(units, unit{vowel: indicVowels[at]})
		case indicSigns[at] != "" && last != nil:
			last.vowel, last.inherent = indicSigns[at], false
		case at == 0x4D && last != nil:
			// A final half-letter in Malayalam is sounded with a short "u".
			final := i == len(runes)-1
			if block == malayalam && final && !last.chill {
				last.vowel, last.inherent = "u", false
				continue
			}
			last.vowel, last.inherent, join = "", false, true
		case at == 0x02 || at == 0x01 || block == gurmukhi && at == 0x70:
			if last == nil {
				continue
			}
			last.coda = "n"
			if block == malayalam || (block == telugu || block == kannada) && i == len(runes)-1 {
				last.coda = "m"
			}
		case at == 0x03 && last != nil:
			last.coda = "h"
		case block == gurmukhi && at == 0x71:
			double = true
		case at >= 0x66 && at <= 0x6F:
			units = append(units, unit{onset: string('0' + at - 0x66)})
		}
	}
	if len(units) == 0 {
		return word
	}
	northern := block == gurmukhi || block == gujarati || block == odia
	habits(units, block, northern)
	if block == gurmukhi || block == gujarati {
		dropSchwas(units)
	}
	// Long vowels are typed short at the end of a word.
	if end := &units[len(units)-1]; end.coda == "" && len(units) > 1 {
		if short, ok := map[string]string{"aa": "a", "ee": "i", "oo": "u"}[end.vowel]; ok {
			end.vowel = short
		}
	}
	var out strings.Builder
	for i, u := range units {
		if u.coda == "n" && i+1 < len(units) {
			if next := units[i+1].onset; next != "" && strings.ContainsRune("pbm", rune(next[0])) {
				u.coda = "m"
			}
		}
		if u.double && u.onset != "" {
			out.WriteByte(u.onset[0])
		}
		out.WriteString(u.onset + u.vowel + u.coda)
	}
	return out.String()
}

// habits are how each language types its sounds.
func habits(units []unit, block rune, northern bool) {
	for i := range units {
		u := &units[i]
		var before, after *unit
		if i > 0 {
			before = &units[i-1]
		}
		if i+1 < len(units) {
			after = &units[i+1]
		}
		afterHalf := u.joined && before != nil
		same := afterHalf && before.letter == u.letter
		doubled := same || after != nil && after.joined && after.letter == u.letter
		medial := i > 0 && !u.joined && before.vowel != ""
		if northern && (u.letter == 0x24) {
			u.onset = "t"
		}
		switch block {
		case malayalam:
			switch {
			// റ്റ is "tt", ന്റ is "nt".
			case u.letter == 0x31 && same:
				before.onset, u.onset = "t", "t"
			case u.letter == 0x31 && afterHalf && (before.letter == 0x28 || before.letter == 0x7B):
				u.onset = "t"
			case u.letter == 0x24 && same:
				before.onset = "t"
			case u.letter == 0x1A && same:
				before.onset = "c"
			case u.letter == 0x1A && afterHalf && before.letter == 0x1E:
				before.onset, u.onset = "n", "j"
			case u.letter == 0x1E && same:
				before.onset, u.onset = "n", "j"
			case u.letter == 0x19 && same:
				before.onset, u.onset = "n", "g"
			case u.letter == 0x15 && afterHalf && before.letter == 0x19:
				before.onset = "n"
			// ട between vowels, and after ണ, is heard as "d".
			case u.letter == 0x1F && !doubled && (medial || afterHalf && before.letter == 0x23):
				u.onset = "d"
			}
		case tamil:
			nasal := afterHalf && (before.letter == 0x19 || before.letter == 0x1E || before.letter == 0x23 || before.letter == 0x28 || before.letter == 0x2E || before.letter == 0x29)
			voiced := !doubled && (medial || nasal)
			switch u.letter {
			case 0x15:
				if voiced {
					u.onset = "g"
				}
			case 0x1F:
				if voiced {
					u.onset = "d"
				}
			case 0x2A:
				if nasal {
					u.onset = "b"
				}
			case 0x1A:
				switch {
				case same:
					before.onset = "c"
				case nasal:
					u.onset = "j"
					if before.letter == 0x1E {
						before.onset = "n"
					}
				case !doubled:
					u.onset = "s"
				}
			case 0x31:
				// ற்ற is "tr", ன்ற is "ndr".
				if same {
					before.onset = "t"
				} else if afterHalf && before.letter == 0x29 {
					u.onset = "dr"
				}
			}
		}
	}
}

// dropSchwas leaves out the built-in "a" sounds as Hindi does, which Punjabi
// and Gujarati share.
func dropSchwas(units []unit) {
	end := &units[len(units)-1]
	if len(units) > 1 && end.inherent && end.coda == "" &&
		(!end.joined || end.onset != "y" && end.onset != "r" && end.onset != "v") {
		end.vowel = ""
	}
	for i := len(units) - 2; i >= 1; i-- {
		u, before, next := &units[i], units[i-1], units[i+1]
		if u.inherent && u.coda == "" && !u.joined && !next.joined && next.vowel != "" && before.vowel != "" && before.coda == "" {
			u.vowel = ""
		}
	}
}
