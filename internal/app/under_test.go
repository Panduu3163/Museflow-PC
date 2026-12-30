package app

import (
	"context"
	"sync"
	"testing"

	"museflow/internal/lyrics"
	"museflow/internal/signin"
)

type memoryKey struct {
	mu    *sync.Mutex
	kept  map[string]string
	named string
}

func (k memoryKey) Save(v string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[k.named] = v
	return nil
}

func (k memoryKey) Load() (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v, ok := k.kept[k.named]; ok {
		return v, nil
	}
	return "", signin.ErrNone
}

func (k memoryKey) Delete() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, k.named)
	return nil
}

func TestLyricsCarryEnglishLettersAndATranslation(t *testing.T) {
	r, _, _ := onlineRig(t)
	a := r.a
	a.words = func(context.Context, string, string, string, float64) (lyrics.Lyrics, error) {
		return lyrics.Parse("[00:01.00]तुम ही हो\n[00:05.00]Quiero bailar contigo\n[00:09.00]toda la noche entera"), nil
	}
	var mu sync.Mutex
	kept := map[string]string{}
	a.keys = func(service string) vault { return memoryKey{&mu, kept, service} }
	calls := 0
	var sent []string
	a.translate = func(_ context.Context, _ lyrics.Translator, key string, lines []string, ask lyrics.Ask) ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		sent = lines
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = ask.To.Code + ": " + l
		}
		return out, nil
	}
	a.playList(a.lists.all, 0)
	a.openPlayer()
	r.settle()
	// Hindi needs nothing; the Spanish waits for a key, and nothing is sent.
	for _, want := range []string{"Tum hi ho", "Set up translation"} {
		if !r.tt.HasText(want) {
			t.Fatalf("no %q", want)
		}
	}
	if calls != 0 {
		t.Fatal("lines were sent with no key")
	}

	// The key is typed in Settings.
	click(t, r.tt, "Set up translation")
	r.settle()
	if a.page != pageSettings || a.settingsTab != "Lyrics" {
		t.Fatal("not taken to the settings")
	}
	a.settingsQuery = "api key"
	r.settle()
	click(t, r.tt, "Google Gemini key")
	r.tt.Type("secret")
	r.settle()
	click(t, r.tt, "Save")
	r.settle()
	if kept["gemini"] != "secret" || !r.tt.HasText("Your Google Gemini key is saved on this PC.") {
		t.Fatal("the key was not kept", kept)
	}
	a.openPlayer()
	r.settle()
	if !r.tt.HasText("en: Quiero bailar contigo") || !r.tt.HasText("Tum hi ho") {
		t.Fatal("no translation")
	}
	if len(sent) != 2 {
		t.Fatal("only the Spanish lines are to be sent", sent)
	}
	// Hidden and shown again, and kept for next time.
	click(t, r.tt, "Translation")
	r.settle()
	if r.tt.HasText("en: Quiero bailar contigo") || r.tt.HasText("Tum hi ho") {
		t.Fatal("still shown")
	}
	click(t, r.tt, "Translation")
	a.underAgain()
	r.settle()
	if !r.tt.HasText("en: Quiero bailar contigo") || calls != 1 {
		t.Fatal("asked again for a song already translated:", calls)
	}
	// Switched off in Settings, only the English letters stay.
	st := a.lib.Settings()
	st.Under.NoTranslate = true
	a.lib.SetSettings(st)
	r.settle()
	if r.tt.HasText("en: Quiero bailar contigo") || !r.tt.HasText("Tum hi ho") {
		t.Fatal("translation was not switched off")
	}
}
