package lyrics

// Hindi (Devanagari) and Urdu lines written in English letters the way people
// type them ("Hinglish"), with no internet. The rules and word lists are those
// of the Android app.
//
// Hindi spelling carries its vowels, so the result is close. Urdu usually
// leaves short vowels out: common lyric words come from a table and the rest
// is a best guess.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func isDevanagari(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= 0x0904 && r <= 0x0963 })
}

func isArabicScript(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r >= 0x0621 && r <= 0x06D3 })
}

// hasUrduLetters looks for letters Urdu uses and Arabic and Persian do not.
func hasUrduLetters(s string) bool { return strings.ContainsAny(s, "ٹڈڑںھہۂےۓ") }

var (
	devanagariRun = regexp.MustCompile(`[\x{0900}-\x{0963}\x{0966}-\x{097F}\x{200C}\x{200D}]+`)
	urduRun       = regexp.MustCompile(`[\x{0610}-\x{061A}\x{0621}-\x{065F}\x{0670}-\x{06D3}\x{06D5}\x{0750}-\x{077F}\x{200C}\x{200D}]+`)
)

// Hinglish writes a Hindi or Urdu line in English letters. It returns "" for
// a line in any other alphabet.
func Hinglish(line string) string {
	var out string
	switch {
	case isDevanagari(line):
		out = devanagariRun.ReplaceAllStringFunc(line, devanagariWord)
		out = strings.NewReplacer("।", ".", "॥", ".").Replace(out)
	case isArabicScript(line):
		out = strings.NewReplacer("،", ",", "۔", ".", "؟", "?").Replace(urduLine(line))
	default:
		return ""
	}
	return capital(strings.TrimSpace(out))
}

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// dotted splits the letters that carry a dot into the letter and the dot, so a
// word matches however the lyrics encode it.
var dotted = strings.NewReplacer(
	"\u0958", "\u0915\u093C", "\u0959", "\u0916\u093C", "\u095A", "\u0917\u093C", "\u095B", "\u091C\u093C",
	"\u095C", "\u0921\u093C", "\u095D", "\u0922\u093C", "\u095E", "\u092B\u093C", "\u095F", "\u092F\u093C",
	"\u0929", "\u0928\u093C", "\u0931", "\u0930\u093C", "\u0934", "\u0933\u093C",
)

// table reads "key=value" pairs separated by spaces.
func table(pairs string, key func(string) string) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Fields(pairs) {
		k, v, _ := strings.Cut(pair, "=")
		out[key(k)] = v
	}
	return out
}

var hindiWords = table("में=mein मैं=main नहीं=nahin यह=yeh ये=ye वह=woh वो=wo हूँ=hoon हूं=hoon हम=hum हमें=humein "+
	"रह=reh वक़्त=waqt वफ़ा=wafa वजह=wajah वादा=waada वजूद=wajood ज़िक्र=zikr जिक्र=jikr फ़िक्र=fikr फिक्र=fikr", dotted.Replace)

var consonants = map[rune]string{
	'क': "k", 'ख': "kh", 'ग': "g", 'घ': "gh", 'ङ': "n",
	'च': "ch", 'छ': "chh", 'ज': "j", 'झ': "jh", 'ञ': "n",
	'ट': "t", 'ठ': "th", 'ड': "d", 'ढ': "dh", 'ण': "n",
	'त': "t", 'थ': "th", 'द': "d", 'ध': "dh", 'न': "n",
	'प': "p", 'फ': "ph", 'ब': "b", 'भ': "bh", 'म': "m",
	'य': "y", 'र': "r", 'ल': "l", 'ळ': "l", 'व': "v",
	'श': "sh", 'ष': "sh", 'स': "s", 'ह': "h",
}

// withDot is how a letter sounds with a dot under it.
var withDot = map[string]string{"k": "q", "kh": "kh", "g": "gh", "j": "z", "d": "d", "dh": "dh", "ph": "f"}

var independentVowels = map[rune]string{
	'अ': "a", 'आ': "aa", 'इ': "i", 'ई': "ee", 'उ': "u", 'ऊ': "oo", 'ऋ': "ri",
	'ए': "e", 'ऐ': "ai", 'ओ': "o", 'औ': "au", 'ऑ': "o", 'ऍ': "e",
}

var vowelSigns = map[rune]string{
	'ा': "aa", 'ि': "i", 'ी': "ee", 'ु': "u", 'ू': "oo", 'ृ': "ri",
	'े': "e", 'ै': "ai", 'ो': "o", 'ौ': "au", 'ॉ': "o", 'ॅ': "e",
}

type syllable struct {
	onset, vowel, coda string
	inherent, cluster  bool
}

func devanagariWord(word string) string {
	text := dotted.Replace(word)
	if known, ok := hindiWords[text]; ok {
		return known
	}
	var syllables []syllable
	join := false
	for _, c := range text {
		consonant := consonants[c]
		var last *syllable
		if len(syllables) > 0 {
			last = &syllables[len(syllables)-1]
		}
		sign, isSign := vowelSigns[c]
		independent, isVowel := independentVowels[c]
		switch {
		case consonant != "":
			// अच्छा is typed "achha", not "achchha".
			if c == 'छ' && join && last != nil && last.onset == "ch" {
				last.onset = ""
			}
			// स्वाद is typed "swaad": v sounds like w after another consonant.
			if c == 'व' && join {
				consonant = "w"
			}
			syllables = append(syllables, syllable{onset: consonant, vowel: "a", inherent: true, cluster: join})
			join = false
		case c == '\u093C' && last != nil:
			if sound := withDot[last.onset]; sound != "" {
				last.onset = sound
			}
		case isSign && last != nil:
			last.vowel, last.inherent = sign, false
		case c == '\u094D' && last != nil:
			last.vowel, last.inherent = "", false
			join = true
		case isVowel:
			// बताए is typed "bataaye".
			glide := ""
			if c == 'ए' && last != nil && (last.vowel == "aa" || last.vowel == "o") {
				glide = "y"
			}
			syllables = append(syllables, syllable{onset: glide, vowel: independent})
		case (c == 'ं' || c == 'ँ') && last != nil:
			last.coda = "n"
		case c == 'ः' && last != nil:
			last.coda = "h"
		case c >= '०' && c <= '९':
			syllables = append(syllables, syllable{onset: string('0' + c - '०')})
		}
	}
	if len(syllables) == 0 {
		return word
	}

	// Hindi drops many of the built-in "a" sounds: at the end of a word (करन is
	// "karan"), and between two voiced syllables (करना is "karna"). A final
	// cluster drops it too (दोस्त is "dost"), except before y, r or v (मित्र is
	// "mitra").
	end := &syllables[len(syllables)-1]
	if len(syllables) > 1 && end.inherent && end.coda == "" &&
		(!end.cluster || end.onset != "y" && end.onset != "r" && end.onset != "v") {
		end.vowel = ""
	}
	for i := len(syllables) - 2; i >= 1; i-- {
		s, before, next := &syllables[i], syllables[i-1], syllables[i+1]
		if s.inherent && s.coda == "" && !s.cluster && !next.cluster && next.vowel != "" && before.vowel != "" && before.coda == "" {
			s.vowel = ""
		}
	}
	// Long vowels are typed short at the end of a word: मेरा is "mera".
	if end.coda == "" {
		switch end.vowel {
		case "aa":
			end.vowel = "a"
		case "ee":
			end.vowel = "i"
		case "oo":
			end.vowel = "u"
		}
	}
	var out strings.Builder
	for i, s := range syllables {
		if s.coda == "n" && i+1 < len(syllables) {
			if next := syllables[i+1].onset; next != "" && strings.ContainsRune("pbm", rune(next[0])) {
				s.coda = "m"
			}
		}
		out.WriteString(s.onset + s.vowel + s.coda)
	}
	return out.String()
}

var urduWords = table("میں=mein ہے=hai ہیں=hain ہوں=hoon ہو=ho تھا=tha تھی=thi تھے=the تم=tum تو=tu تیرا=tera "+
	"تیری=teri تیرے=tere میرا=mera میری=meri میرے=mere مجھے=mujhe مجھ=mujh تجھے=tujhe تجھ=tujh "+
	"ہم=hum ہمیں=humein ہماری=hamari ہمارا=hamara آپ=aap وہ=woh یہ=yeh اس=is ان=un کا=ka کی=ki "+
	"کے=ke کو=ko سے=se نے=ne پر=par تک=tak بھی=bhi ہی=hi نہ=na نہیں=nahin کیا=kya کیوں=kyun "+
	"کیسے=kaise کیسا=kaisa کب=kab کہاں=kahan یہاں=yahan وہاں=wahan اب=ab جب=jab تب=tab اگر=agar "+
	"مگر=magar لیکن=lekin اور=aur یا=ya کہ=ke جو=jo کوئی=koi کچھ=kuch سب=sab بہت=bahut "+
	"دل=dil جان=jaan عشق=ishq محبت=mohabbat پیار=pyaar یاد=yaad یادیں=yaadein بات=baat باتیں=baatein "+
	"رات=raat دن=din صبح=subah شام=shaam زندگی=zindagi دنیا=duniya آنکھ=aankh آنکھیں=aankhein "+
	"خواب=khwab چاند=chaand ستارے=sitare آسمان=aasman زمین=zameen ہوا=hawa بارش=baarish پانی=paani "+
	"درد=dard غم=gham خوشی=khushi آنسو=aansu ساتھ=saath پاس=paas دور=door قریب=qareeb وقت=waqt "+
	"لمحہ=lamha سفر=safar راستہ=rasta منزل=manzil گھر=ghar شہر=shehar نام=naam چہرہ=chehra "+
	"نظر=nazar لب=lab ہونٹ=honth سانس=saans دھڑکن=dhadkan روح=rooh خدا=khuda رب=rab دعا=dua "+
	"سجدہ=sajda عبادت=ibadat صنم=sanam ساجن=saajan سجنا=sajna یار=yaar دوست=dost جانا=jaana "+
	"آنا=aana آ=aa جا=ja گیا=gaya گئی=gayi گئے=gaye آیا=aaya آئی=aayi آئے=aaye ہونا=hona "+
	"کرنا=karna کر=kar کرے=kare کروں=karoon رہا=raha رہی=rahi رہے=rahe رہنا=rehna دیکھ=dekh "+
	"دیکھا=dekha سن=sun سنا=suna کہہ=keh کہا=kaha مل=mil ملا=mila ملے=mile چل=chal چلا=chala "+
	"لے=le دے=de دیا=diya لیا=liya بن=bin بنا=bina لگا=laga لگی=lagi لگے=lage سکتا=sakta "+
	"چاہوں=chahoon چاہت=chahat تنہا=tanha تنہائی=tanhai اکیلا=akela ہمیشہ=hamesha کبھی=kabhi "+
	"رہ=reh او=o دیے=diye چین=chain نین=nain نشاں=nishan بہہ=beh یہی=yahi وہی=wahi ستم=sitam "+
	"ہاں=haan اوہ=oh مجبوری=majboori نئیں=nai پرواہ=parwah بےپرواہ=beparwah رنگ=rang سنگ=sang ذرا=zara "+
	"خیال=khayal حال=haal جہاں=jahan کہیں=kahin نوں=nu دی=di دا=da وی=vi سی=si توں=tu "+
	"بھلایا=bhulaya بھلائے=bhulaye بھلانا=bhulana بھلاؤں=bhulaoon "+
	"ابھی=abhi پھر=phir بس=bas ایک=ek دو=do خود=khud طرح=tarah لیے=liye لئے=liye والا=wala والے=wale",
	func(k string) string { return k })

var urduConsonants = map[rune]string{
	'ب': "b", 'پ': "p", 'ت': "t", 'ٹ': "t", 'ث': "s", 'ج': "j", 'چ': "ch",
	'ح': "h", 'خ': "kh", 'د': "d", 'ڈ': "d", 'ذ': "z", 'ر': "r", 'ڑ': "r",
	'ز': "z", 'ژ': "zh", 'س': "s", 'ش': "sh", 'ص': "s", 'ض': "z", 'ط': "t",
	'ظ': "z", 'غ': "gh", 'ف': "f", 'ق': "q", 'ک': "k", 'گ': "g", 'ل': "l",
	'م': "m", 'ن': "n", 'ہ': "h", 'ھ': "h", 'ݨ': "n",
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

var (
	// Words that follow "بھلا" when it means "forget" (bhula) rather than
	// "good" (bhala).
	forgetFollowers = words("نہ دیا دے دو دوں دیں دی دیے پایا پائے پاؤں پاتا سکا سکی سکے سکیں سکوں سکتا سکتے سکتی کر")
	// Words after which "تو" is the particle "to" rather than "tu" (you).
	beforeParticle = words("اب ابھی یہ وہ ہم تم میں ہے ہیں ہو تھا تھی ہوتا نہیں پھر کبھی مگر لیکن")
)

// isMark says whether c is a short-vowel or other mark above or below a letter.
func isMark(c rune) bool {
	return c >= 0x0610 && c <= 0x061A || c >= 0x064B && c <= 0x065F || c == 0x0670
}

var urduSpelling = strings.NewReplacer("ي", "ی", "ك", "ک", "\u200C", "", "\u200D", "")

func bare(word string) string {
	return strings.Map(func(r rune) rune {
		if isMark(r) {
			return -1
		}
		return r
	}, word)
}

// urduLine converts a line. Some spellings stand for two words; the neighbours
// say which one is meant.
func urduLine(line string) string {
	var all []string
	for _, w := range urduRun.FindAllString(line, -1) {
		all = append(all, bare(urduSpelling.Replace(w)))
	}
	at := func(i int) string {
		if i < 0 || i >= len(all) {
			return ""
		}
		return all[i]
	}
	index := 0
	return urduRun.ReplaceAllStringFunc(line, func(found string) string {
		i := index
		index++
		switch {
		case all[i] == "بھلا" && forgetFollowers[at(i+1)]:
			return "bhula"
		// A written "u" mark (تُو) settles it as "tu".
		case all[i] == "تو" && !strings.ContainsRune(found, 0x064F) && (beforeParticle[at(i-1)] || i == 0 && at(i+1) == "کیا"):
			return "to"
		case all[i] == "میں" && (i == 0 || at(i+1) == "تو"):
			return "main"
		}
		return urduWord(found)
	})
}

func urduWord(word string) string {
	letters := []rune(urduSpelling.Replace(word))
	plain := []rune(bare(string(letters)))
	if known, ok := urduWords[string(plain)]; ok {
		return known
	}
	at := func(i int) rune {
		if i < 0 || i >= len(letters) {
			return 0
		}
		return letters[i]
	}
	out := ""
	for i, c := range letters {
		first, last := i == 0, i == len(letters)-1
		previous, next := at(i-1), at(i+1)
		consonant := urduConsonants[c]
		switch {
		case c == 'ہ' && last && !first:
			if previous == 'ا' {
				out += "h"
			} else {
				out += "a"
			}
		case consonant != "":
			out += consonant
		case c == 'آ':
			out += "aa"
		case c == 'ا' || c == 'ع':
			out += "a"
		case c == 'و':
			if first || next == 'ا' || next == 'آ' {
				out += "w"
			} else {
				out += "o"
			}
		case c == 'ؤ':
			out += "o"
		case c == 'ی':
			switch {
			case first:
				out += "y"
			case next == 'ا' || next == 'ے':
				if previous == 'ا' || previous == 'و' {
					out += "y"
				} else {
					out += "iy"
				}
			case next == 'ں' && i == len(letters)-2:
				out += "ei"
			case last:
				out += "i"
			default:
				out += "ee"
			}
		case c == 'ے' || c == 'ۓ':
			out += "e"
		case c == 'ئ':
			if next != 'ی' && next != 'ے' {
				out += "i"
			}
		case c == 'ں':
			out += "n"
		// A short-vowel mark adds nothing when the next letter already spells
		// the vowel.
		case c == 0x064E:
			if !strings.HasSuffix(out, "a") && next != 'ے' {
				out += "a"
			}
		case c == 0x0650:
			if next != 'ی' && next != 'ے' {
				out += "i"
			}
		case c == 0x064F:
			if next != 'و' {
				out += "u"
			}
		case c == 0x0651:
			out += urduConsonants[previous]
		}
	}
	// Unwritten short vowel: give a word that starts with two consonants an "a"
	// between them (after the whole of "bh", "kh" and so on).
	if len(plain) > 1 {
		opening := urduConsonants[plain[0]]
		if opening != "" && !isMark(at(1)) {
			second, cut := 1, len(opening)
			if plain[1] == 'ھ' {
				second, cut = 2, cut+1
			}
			if second < len(plain) && urduConsonants[plain[second]] != "" && cut <= len(out) {
				out = out[:cut] + "a" + out[cut:]
			}
		}
	}
	if out == "" {
		return word
	}
	return out
}
