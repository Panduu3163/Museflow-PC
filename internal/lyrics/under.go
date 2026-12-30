package lyrics

// What goes under each line, as on the Android app:
//   - English and Bangla: nothing.
//   - Hindi, Urdu and the other Indian languages: the same words in English
//     letters (nothing if they already are).
//   - Any other language: a translation.
// Which of these a line needs is worked out here, without the internet, so
// that only lines in other languages are ever sent anywhere.

import (
	"strings"
	"unicode"
)

type script int

const (
	noScript script = iota
	latin
	devanagari
	arabic
	bengali
	hangul
	japanese
	han
	indic
	otherScript
)

// scriptOf is the alphabet most of the line's letters belong to.
func scriptOf(line string) script {
	var counts [otherScript + 1]int
	for _, r := range line {
		if !unicode.IsLetter(r) {
			continue
		}
		switch {
		// Japanese mixes its syllables with Chinese characters; any syllable
		// marks the line as Japanese.
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			return japanese
		case unicode.Is(unicode.Latin, r):
			counts[latin]++
		case unicode.Is(unicode.Devanagari, r):
			counts[devanagari]++
		case unicode.Is(unicode.Arabic, r):
			counts[arabic]++
		case unicode.Is(unicode.Bengali, r):
			counts[bengali]++
		case unicode.Is(unicode.Hangul, r):
			counts[hangul]++
		case unicode.Is(unicode.Han, r):
			counts[han]++
		case isIndic(r):
			counts[indic]++
		default:
			counts[otherScript]++
		}
	}
	best := noScript
	for s := latin; s <= otherScript; s++ {
		if counts[s] > counts[best] {
			best = s
		}
	}
	return best
}

var (
	marathiWords = words("आहे आहेत नाही मला तुला माझ्या माझा माझी तुझ्या तुझा तुझी आणि कसा झाला झाली")
	nepaliWords  = words("छ छु छन् हुन्छ मलाई तिमी तिम्रो मेरो हामी गर्छु भएको पनि थियो")
	// Words common in Hindi, Urdu and Bangla lyrics that rarely appear in
	// Latin-script languages.
	southAsianWords = words("hai hain hoon mein tum tera teri tere mera meri mere nahi nahin kya kyun dil pyaar pyar ishq " +
		"yaar kahan yahan aankhein aankhon ankhon sanam zindagi mujhe tujhe kuch saath jaoon tumhare tumhaare tumi ami amar tomar " +
		"tomake amake bhalobashi bhalobasha jibon keno kotha")
	// Words that mark a line as English and that other languages do not share.
	englishWords = words("the you i and to it of is your be don't that we can know like just but with for this when what my love " +
		"are was have not i'm it's you're i'll all from they she he her his there here will would could now never if up out get got " +
		"one baby how why where been than then them yeah oh way down back want need feel heart time night")
)

// usesEverydayWords wants two different words only that language would use, so
// that one borrowed or poetic word is not enough. Haryanvi, Bhojpuri,
// Rajasthani and poetic Hindi would otherwise be taken for Marathi or Nepali.
func usesEverydayWords(text string, known map[string]bool) bool {
	found := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("।,.!?", r) }) {
		if known[w] {
			found[w] = true
		}
	}
	return len(found) >= 2
}

func latinWords(text string) []string {
	return strings.FieldsFunc(strings.ReplaceAll(strings.ToLower(text), "’", "'"), func(r rune) bool {
		return !unicode.IsLetter(r) && r != '\''
	})
}

func share(found []string, known map[string]bool) (hits int) {
	for _, w := range found {
		if known[w] {
			hits++
		}
	}
	return hits
}

// typedSouthAsian says the text is Hindi, Urdu or Bangla typed in English
// letters.
func typedSouthAsian(text string) bool {
	found := latinWords(text)
	known := share(found, southAsianWords)
	return known >= 2 && known*8 >= len(found)
}

// looksEnglish says at least tenths in ten of the words are everyday English.
// A whole song is asked for more than a single line, so that an English chorus
// does not hide the Spanish around it.
func looksEnglish(text string, tenths int) bool {
	found := latinWords(text)
	return len(found) > 0 && share(found, englishWords)*10 >= len(found)*tenths
}

// Under says what each line needs: roman holds the English letters for Hindi
// and Urdu lines, and foreign lists the lines in other languages than target
// (a code such as "en"), which only a translation can help with.
func Under(lines []string, target string) (roman []string, foreign []int) {
	roman = make([]string, len(lines))
	// The lines of one alphabet are judged together, so a Korean or Hindi song
	// with English lines is not taken for one language.
	group := map[script]string{}
	scripts := make([]script, len(lines))
	for i, line := range lines {
		scripts[i] = scriptOf(line)
		group[scripts[i]] += line + "\n"
	}
	_, isJapanese := group[japanese]
	everyLatin := latinWords(group[latin])
	distinct := map[string]bool{}
	for _, w := range everyLatin {
		distinct[w] = true
	}
	// A few syllables such as "la la la" are no language at all.
	latinForeign := len(distinct) >= 4 && !looksEnglish(group[latin], 3) && !typedSouthAsian(group[latin])
	need := func(i int, language string) {
		if language == "" || language != target {
			foreign = append(foreign, i)
		}
	}
	for i, line := range lines {
		switch scripts[i] {
		case noScript, bengali:
		case devanagari:
			roman[i] = Hinglish(line)
			// Marathi and Nepali are translated as well.
			switch {
			case usesEverydayWords(group[devanagari], marathiWords):
				need(i, "mr")
			case usesEverydayWords(group[devanagari], nepaliWords):
				need(i, "ne")
			}
		case arabic:
			if hasUrduLetters(group[arabic]) {
				roman[i] = Hinglish(line)
			} else {
				need(i, "ar")
			}
		case latin:
			if latinForeign && !looksEnglish(line, 2) && !typedSouthAsian(line) {
				need(i, "")
			}
		case indic:
			roman[i] = Indic(line)
		case hangul:
			need(i, "ko")
		case japanese:
			need(i, "ja")
		case han:
			if isJapanese {
				need(i, "ja")
			} else {
				need(i, "zh")
			}
		default:
			need(i, "")
		}
	}
	return roman, foreign
}

// SameWords says a translation says nothing the line did not.
func SameWords(a, b string) bool { return letters(a) == letters(b) }
