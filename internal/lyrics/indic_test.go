package lyrics

import "testing"

func TestIndianLanguagesInEnglishLetters(t *testing.T) {
	for line, want := range map[string]string{
		// Malayalam, from a song.
		"അവളുടെ കരിമഷി മിഴി ഉണ്ടല്ലൊ":          "Avalude karimashi mizhi undallo",
		"മിഴികളിൽ നിറയുന്ന മൊഴിയുണ്ടല്ലൊ":      "Mizhikalil nirayunna mozhiyundallo",
		"കാറ്റിൻ തൂവൽ പോലെ മെല്ലെ തഴുകാനേ":     "Kaattin thooval pole melle thazhukaane",
		"മോഹം പൂത്തെൻ നെഞ്ചിന്നുള്ളിൽ മഴ പോലെ": "Moham pootthen nenjinnullil mazha pole",
		"മറുപടി പറയുവാൻ മടിയുണ്ടല്ലൊ":          "Marupadi parayuvaan madiyundallo",
		"നിന്റെ നുണക്കുഴി കണ്ടപ്പൊ":            "Ninte nunakkuzhi kandappo",
		"Mm, ആ": "Mm, aa",
		// The others.
		"நான் உன்னை காதலிக்கிறேன்": "Naan unnai kaathalikkiren",
		"నీతో నేను":  "Neetho nenu",
		"ನನ್ನ ಮನಸು":  "Nanna manasu",
		"ਤੇਰਾ ਸੱਚਾ":  "Tera saccha",
		"પ્રેમ કરું": "Prem karu",
	} {
		got := Indic(line)
		if line == "પ્રેમ કરું" {
			// The nasal may be kept.
			if got != "Prem karun" && got != want {
				t.Errorf("%s became %q", line, got)
			}
			continue
		}
		if got != want {
			t.Errorf("%s became %q, not %q", line, got, want)
		}
	}
	if Indic("plain words") != "" {
		t.Error("English has nothing to sound out")
	}
	roman, foreign := Under([]string{"അവളുടെ കരിമഷി", "नमस्ते दोस्त", "안녕"}, "en")
	if roman[0] == "" || roman[1] == "" || len(foreign) != 1 || foreign[0] != 2 {
		t.Errorf("got %q, translate %v", roman, foreign)
	}
}
