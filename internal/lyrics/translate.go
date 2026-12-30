package lyrics

// Translation by the services the Android app offers, with the listener's own
// key. Nothing is sent without one.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Translator is a service that can translate lines.
type Translator struct {
	ID, Label string
	Model     string // empty for a service that is no language model
	URL       string
	KeyPage   string // where a key is had
}

// Translators are the services, the first being the one used until another is
// chosen.
var Translators = []Translator{
	{"gemini", "Google Gemini", "gemini-flash-lite-latest", "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", "https://aistudio.google.com/apikey"},
	{"groq", "Groq", "openai/gpt-oss-120b", "https://api.groq.com/openai/v1/chat/completions", "https://console.groq.com/keys"},
	{"openrouter", "OpenRouter", "openrouter/free", "https://openrouter.ai/api/v1/chat/completions", "https://openrouter.ai/keys"},
	{"mistral", "Mistral", "mistral-small-latest", "https://api.mistral.ai/v1/chat/completions", "https://console.mistral.ai/api-keys"},
	{"deepl", "DeepL", "", "https://api.deepl.com/v2/translate", "https://www.deepl.com/pro-api"},
}

// TranslatorFor returns the service with that ID, or the first.
func TranslatorFor(id string) Translator {
	i := slices.IndexFunc(Translators, func(t Translator) bool { return t.ID == id })
	return Translators[max(i, 0)]
}

// Language is one that lyrics can be translated into.
type Language struct{ Code, Name string }

// Languages begin with English, the one used until another is chosen.
var Languages = []Language{
	{"en", "English"}, {"bn", "Bangla"}, {"hi", "Hindi"}, {"ur", "Urdu"}, {"ar", "Arabic"}, {"es", "Spanish"},
	{"fr", "French"}, {"de", "German"}, {"pt", "Portuguese"}, {"it", "Italian"}, {"ru", "Russian"}, {"tr", "Turkish"},
	{"id", "Indonesian"}, {"ja", "Japanese"}, {"ko", "Korean"}, {"zh", "Chinese"},
}

// LanguageFor returns the language with that code, or English.
func LanguageFor(code string) Language {
	i := slices.IndexFunc(Languages, func(l Language) bool { return l.Code == code })
	return Languages[max(i, 0)]
}

// Ask is what is wanted for each line.
type Ask struct {
	To      Language
	Literal bool // word for word rather than as a poet would
	// Sound asks for how the line is pronounced, in English letters, instead
	// of what it means.
	Sound bool
}

// Translate returns one string for each line, in order. Lines that repeat, as
// choruses do, are sent once.
func Translate(ctx context.Context, client *http.Client, service Translator, key string, lines []string, ask Ask) ([]string, error) {
	var unique []string
	place := map[string]int{}
	for _, line := range lines {
		if _, ok := place[line]; !ok {
			place[line] = len(unique)
			unique = append(unique, line)
		}
	}
	var done []string
	// DeepL takes 50 lines at a time.
	for batch := range slices.Chunk(unique, 50) {
		var out []string
		var err error
		if service.Model == "" {
			if ask.Sound {
				return nil, errors.New(service.Label + " cannot write lines as they sound")
			}
			out, err = deepl(ctx, client, service, key, batch, ask.To)
		} else {
			out, err = model(ctx, client, service, key, batch, ask)
		}
		if err != nil {
			return nil, err
		}
		// A missing line would put every later one under the wrong words.
		if len(out) != len(batch) {
			return nil, errors.New("the translation came back with lines missing; try again")
		}
		done = append(done, out...)
	}
	all := make([]string, len(lines))
	for i, line := range lines {
		all[i] = strings.TrimSpace(done[place[line]])
	}
	return all, nil
}

func model(ctx context.Context, client *http.Client, service Translator, key string, lines []string, ask Ask) ([]string, error) {
	style := "Keep the emotion and the natural meaning of each line."
	if ask.Literal {
		style = "Translate closely, word for word, to help someone learning the language."
	}
	system := fmt.Sprintf("You translate song lyrics line by line into %s. %s Return a line that is already in %s unchanged.", ask.To.Name, style, ask.To.Name)
	if ask.Sound {
		system = "You write song lyrics in English letters exactly as they are pronounced. Do not translate. Return a line already in Latin letters unchanged."
	}
	system += fmt.Sprintf(" Return ONLY a JSON array of EXACTLY %d strings, one for each input line, in order, never merging or skipping lines.", len(lines))
	input, err := json.Marshal(lines)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	err = post(ctx, client, service.URL, "Bearer "+key, map[string]any{
		"model":       service.Model,
		"temperature": 0.2,
		"messages":    []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": string(input)}},
	}, &answer)
	if err != nil {
		return nil, err
	}
	if len(answer.Choices) == 0 {
		return nil, errors.New("the translation service sent nothing back")
	}
	// The array may come wrapped in a code fence or a sentence.
	content := answer.Choices[0].Message.Content
	from, to := strings.Index(content, "["), strings.LastIndex(content, "]")
	var out []string
	if from < 0 || to < from || json.Unmarshal([]byte(content[from:to+1]), &out) != nil {
		return nil, errors.New("the translation could not be read; try again")
	}
	return out, nil
}

func deepl(ctx context.Context, client *http.Client, service Translator, key string, lines []string, to Language) ([]string, error) {
	address := service.URL
	// Keys of the free plan end in ":fx" and have their own address.
	if strings.HasSuffix(key, ":fx") {
		address = strings.Replace(address, "api.deepl.com", "api-free.deepl.com", 1)
	}
	code := strings.ToUpper(to.Code)
	if code == "ZH" {
		code = "ZH-HANS"
	}
	var answer struct {
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	err := post(ctx, client, address, "DeepL-Auth-Key "+key, map[string]any{"text": lines, "target_lang": code, "preserve_formatting": true}, &answer)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range answer.Translations {
		out = append(out, t.Text)
	}
	return out, nil
}

// post sends body as JSON and reads the answer, trying once more when the
// service is busy for a moment.
func post(ctx context.Context, client *http.Client, address, authorization string, body, into any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authorization)
		req.Header.Set("User-Agent", "MuseFlow-PC")
		resp, err := client.Do(req)
		if err != nil {
			return errors.New("the translation service could not be reached")
		}
		got, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}
		switch {
		case resp.StatusCode == http.StatusOK:
			return json.Unmarshal(got, into)
		case resp.StatusCode >= 500 && attempt == 0:
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return errors.New("the key was not accepted; check it in Settings")
		case resp.StatusCode == http.StatusTooManyRequests:
			return errors.New("the free limit of this service is used up for now; try again later")
		case resp.StatusCode >= 500:
			return errors.New("the translation service is busy; try again in a moment")
		}
		return fmt.Errorf("the translation service answered HTTP %d", resp.StatusCode)
	}
}
