package lyrics

// Alphabets whose letters each stand for a sound can be written in English
// letters without the internet: Korean, the Japanese syllables, Russian and
// its neighbours, and Greek. Chinese characters cannot, without a dictionary.

import (
	"strings"
	"unicode"
)

var (
	koreanInitial = []string{"g", "kk", "n", "d", "tt", "r", "m", "b", "pp", "s", "ss", "", "j", "jj", "ch", "k", "t", "p", "h"}
	koreanMedial  = []string{"a", "ae", "ya", "yae", "eo", "e", "yeo", "ye", "o", "wa", "wae", "oe", "yo", "u", "wo", "we", "wi", "yu", "eu", "ui", "i"}
	koreanFinal   = []string{"", "k", "k", "k", "n", "n", "n", "t", "l", "k", "m", "l", "l", "l", "p", "l", "m", "p", "p", "t", "t", "ng", "t", "t", "k", "t", "p", "t"}
	// Before a vowel a closing consonant moves over to it: what stays, and
	// what moves.
	koreanLink = map[int][2]string{
		1: {"", "g"}, 2: {"", "kk"}, 3: {"k", "s"}, 4: {"", "n"}, 5: {"n", "j"}, 6: {"", "n"}, 7: {"", "d"},
		8: {"", "r"}, 9: {"l", "g"}, 10: {"l", "m"}, 11: {"l", "b"}, 12: {"l", "s"}, 13: {"l", "t"}, 14: {"l", "p"},
		15: {"", "r"}, 16: {"", "m"}, 17: {"", "b"}, 18: {"p", "s"}, 19: {"", "s"}, 20: {"", "ss"}, 22: {"", "j"},
		23: {"", "ch"}, 24: {"", "k"}, 25: {"", "t"}, 26: {"", "p"}, 27: {"", ""},
	}
)

var kana = table("あ=a い=i う=u え=e お=o か=ka き=ki く=ku け=ke こ=ko が=ga ぎ=gi ぐ=gu げ=ge ご=go "+
	"さ=sa し=shi す=su せ=se そ=so ざ=za じ=ji ず=zu ぜ=ze ぞ=zo た=ta ち=chi つ=tsu て=te と=to だ=da ぢ=ji づ=zu で=de ど=do "+
	"な=na に=ni ぬ=nu ね=ne の=no は=ha ひ=hi ふ=fu へ=he ほ=ho ば=ba び=bi ぶ=bu べ=be ぼ=bo ぱ=pa ぴ=pi ぷ=pu ぺ=pe ぽ=po "+
	"ま=ma み=mi む=mu め=me も=mo や=ya ゆ=yu よ=yo ら=ra り=ri る=ru れ=re ろ=ro わ=wa を=o ん=n ゔ=vu "+
	"ぁ=a ぃ=i ぅ=u ぇ=e ぉ=o ゃ=ya ゅ=yu ょ=yo ゎ=wa", func(k string) string { return k })

var cyrillic = table("а=a б=b в=v г=g д=d е=e ё=yo ж=zh з=z и=i й=y к=k л=l м=m н=n о=o п=p р=r с=s т=t у=u ф=f "+
	"х=kh ц=ts ч=ch ш=sh щ=shch ы=y э=e ю=yu я=ya і=i ї=yi є=ye ґ=g ђ=dj ј=j љ=lj њ=nj ћ=c џ=dz ў=w", func(k string) string { return k })

var greek = table("α=a β=v γ=g δ=d ε=e ζ=z η=i θ=th ι=i κ=k λ=l μ=m ν=n ξ=x ο=o π=p ρ=r σ=s ς=s τ=t υ=y φ=f χ=ch ψ=ps ω=o "+
	"ά=a έ=e ή=i ί=i ό=o ύ=y ώ=o ϊ=i ϋ=y ΐ=i ΰ=y", func(k string) string { return k })

// SoundOut writes a line of one of those alphabets in English letters. It
// returns "" when the line has none, or has letters it cannot sound out.
func SoundOut(line string) string {
	runes := []rune(line)
	var out strings.Builder
	converted, doubled := false, false
	// put adds a sound, doubling its first consonant after a small "tsu".
	put := func(sound string) {
		if doubled && sound != "" {
			out.WriteByte(sound[0])
			doubled = false
		}
		out.WriteString(sound)
		converted = true
	}
	moved := ""
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		low := unicode.ToLower(r)
		// Katakana is read as the hiragana it mirrors.
		h := r
		if r >= 'ァ' && r <= 'ヶ' {
			h = r - 0x60
		}
		switch {
		case r >= 0xAC00 && r <= 0xD7A3:
			n := int(r - 0xAC00)
			first, vowel, last := koreanInitial[n/588], koreanMedial[n%588/28], n%28
			if moved != "" {
				first, moved = moved, ""
			}
			closing := koreanFinal[last]
			if i+1 < len(runes) && runes[i+1] >= 0xAC00 && runes[i+1] <= 0xD7A3 {
				next := int(runes[i+1]-0xAC00) / 588
				if link, ok := koreanLink[last]; ok && next == 11 {
					closing, moved = link[0], link[1]
				} else if last == 8 && next == 5 {
					// Two of ㄹ together sound as "ll".
					moved = "l"
				}
			}
			put(first + vowel + closing)
		case h == 'っ':
			doubled = true
		case r == 'ー':
			if s := out.String(); s != "" && strings.ContainsRune("aeiou", rune(s[len(s)-1])) {
				out.WriteByte(s[len(s)-1])
			}
		case kana[string(h)] != "":
			sound := kana[string(h)]
			// き followed by a small ゃ is "kya".
			if i+1 < len(runes) {
				small := runes[i+1]
				if small >= 'ァ' && small <= 'ヶ' {
					small -= 0x60
				}
				if (small == 'ゃ' || small == 'ゅ' || small == 'ょ') && strings.HasSuffix(sound, "i") && len(sound) > 1 {
					glide := kana[string(small)]
					stem := sound[:len(sound)-1]
					if stem == "sh" || stem == "ch" || stem == "j" {
						glide = glide[1:]
					}
					sound = stem + glide
					i++
				}
			}
			put(sound)
		case cyrillic[string(low)] != "" || low == 'ъ' || low == 'ь':
			sound := cyrillic[string(low)]
			if low != r {
				sound = capital(sound)
			}
			put(sound)
		case greek[string(low)] != "":
			sound := greek[string(low)]
			if low != r {
				sound = capital(sound)
			}
			put(sound)
		case unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r):
			return ""
		case r == '、':
			out.WriteString(", ")
		case r == '。':
			out.WriteString(". ")
		case r == '　':
			out.WriteByte(' ')
		default:
			out.WriteRune(r)
		}
	}
	if !converted {
		return ""
	}
	return capital(strings.TrimSpace(out.String()))
}
