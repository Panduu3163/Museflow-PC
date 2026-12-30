package lyrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// The spellings the Android app's tests expect, many from songs that came out
// wrong on the first try.
func TestHindiAndUrduInEnglishLetters(t *testing.T) {
	for line, want := range map[string]string{
		"तुम ही हो": "Tum hi ho", "मेरा प्यार": "Mera pyaar", "करना": "Karna", "धड़कन": "Dhadkan", "ज़िंदगी": "Zindagi",
		"मैं नहीं हूँ": "Main nahin hoon", "دل میرا": "Dil mera", "تم ہی ہو": "Tum hi ho",
		"حبیبی پرواہ": "Habeebi parwah", "سمجھاواں": "Samjhawan", "ٹکرایا": "Takraya", "دیے": "Diye",
		"بھرنے": "Bharne", "سکیں": "Sakein", "رہ گئے": "Reh gaye", "آݨ": "Aan",
		"हम रह": "Hum reh", "अच्छा": "Achha", "बताए": "Bataaye", "हुस्न दोस्त": "Husn dost", "वक़्त": "Waqt",
		"ज़िक्र": "Zikr", "स्वाद": "Swaad", "گُزر": "Guzr", "ہِجر": "Hijr", "راہ": "Rah",
		"کہ تجھے ہم بھلا نہ سکیں": "Ke tujhe hum bhula na sakein",
		"اور اب تو میرے زخم":      "Aur ab to mere zakhm",
		"بھلا کیوں":               "Bhala kyun", "تو جو ملا": "Tu jo mila", "میں تو تیرا": "Main to tera", "دل میں": "Dil mein",
		"Already English": "",
	} {
		if got := Hinglish(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}

func TestOtherAlphabetsAreSoundedOut(t *testing.T) {
	for line, want := range map[string]string{
		"사랑해": "Saranghae", "음악": "Eumak", "좋아": "Joa", "빨라": "Ppalla",
		"さくら": "Sakura", "きょう がっこう": "Kyou gakkou", "コーヒー": "Koohii", "しゃしん": "Shashin",
		"Привет мир": "Privet mir", "Καλημέρα": "Kalimera",
		"夜に駆ける": "", "Plain words": "",
	} {
		if got := SoundOut(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}

func TestOnlyOtherLanguagesNeedTranslating(t *testing.T) {
	for _, c := range []struct {
		name, target string
		lines        []string
		foreign      []int
	}{
		{"English", "bn", []string{"Look how they shine for you", "And everything you do"}, nil},
		{"Bangla", "en", []string{"আমার সোনার বাংলা"}, nil},
		{"Hindi with English", "en", []string{"तुम ही हो", "I love you"}, nil},
		{"typed Hindi", "en", []string{"Jaoon kahan tumhaare siwa", "Tum mere ho"}, nil},
		{"typed Bangla", "en", []string{"ami tomake bhalobashi"}, nil},
		{"Urdu", "en", []string{"میں یہاں ہوں"}, nil},
		{"Arabic", "en", []string{"حبيبي يا نور العين"}, []int{0}},
		{"Korean with English", "en", []string{"보고 싶다", "Stay with me"}, []int{0}},
		{"Korean for a Korean", "ko", []string{"보고 싶다"}, nil},
		{"Japanese", "en", []string{"夜に駆ける"}, []int{0}},
		{"Spanish", "en", []string{"Quiero bailar contigo", "toda la noche", "I love you so much"}, []int{0, 1}},
		{"French", "en", []string{"Mon ami, dis-moi où tu vas"}, []int{0}},
		{"Braj is not Nepali", "en", []string{"मेरो कान्हा", "मेरो श्याम"}, nil},
		{"Nepali", "en", []string{"तिमी मेरो हौ"}, []int{0}},
		{"nonsense syllables", "en", []string{"la la la", "na na"}, nil},
	} {
		if _, foreign := Under(c.lines, c.target); !slices.Equal(foreign, c.foreign) {
			t.Errorf("%s: got %v, want %v", c.name, foreign, c.foreign)
		}
	}
	roman, _ := Under([]string{"तुम ही हो", "I love you", ""}, "en")
	if !slices.Equal(roman, []string{"Tum hi ho", "", ""}) {
		t.Error(roman)
	}
}

// A service that answers as the language models do.
func TestTranslationKeepsOneLineEach(t *testing.T) {
	var sent []string
	answer := func(lines []string) string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = "<" + l + ">"
		}
		data, _ := json.Marshal(out)
		return "```json\n" + string(data) + "\n```"
	}
	short := false
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK || r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(max(status, http.StatusUnauthorized))
			return
		}
		var body struct {
			Messages []struct{ Content string }
		}
		json.NewDecoder(r.Body).Decode(&body)
		json.Unmarshal([]byte(body.Messages[1].Content), &sent)
		content := answer(sent)
		if short {
			content = `["only one"]`
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	defer server.Close()
	service := Translators[0]
	service.URL = server.URL
	ask := Ask{To: LanguageFor("en")}
	got, err := Translate(context.Background(), server.Client(), service, "k", []string{"uno", "dos", "uno"}, ask)
	if err != nil || !slices.Equal(got, []string{"<uno>", "<dos>", "<uno>"}) || !slices.Equal(sent, []string{"uno", "dos"}) {
		t.Fatal(got, sent, err)
	}
	short = true
	if _, err := Translate(context.Background(), server.Client(), service, "k", []string{"uno", "dos"}, ask); err == nil {
		t.Fatal("lines went missing and nothing was said")
	}
	status = http.StatusTooManyRequests
	if _, err := Translate(context.Background(), server.Client(), service, "k", []string{"uno"}, ask); err == nil || !strings.Contains(err.Error(), "free limit") {
		t.Fatal(err)
	}
}
