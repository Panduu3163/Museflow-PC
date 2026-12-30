package lyrics

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func made(synced bool, texts ...string) Lyrics {
	out := Lyrics{Synced: synced}
	for i, text := range texts {
		out.Lines = append(out.Lines, Line{At: float64(i + 1), Text: text})
	}
	return out
}

func answering(name string, after time.Duration, l Lyrics, err error) Source {
	return Source{Name: name, Get: func(ctx context.Context, _ Query) (Lyrics, error) {
		select {
		case <-time.After(after):
			return l, err
		case <-ctx.Done():
			return Lyrics{}, ctx.Err()
		}
	}}
}

func TestTheBestAnswerIsTaken(t *testing.T) {
	overall, second = 2*time.Second, 150*time.Millisecond
	defer func() { overall, second = 12*time.Second, 1500*time.Millisecond }()
	q := Query{Title: "Song", Artist: "Singer", Seconds: 100}
	down := errors.New("down")
	for _, c := range []struct {
		name, want string
		sources    []Source
	}{
		{"the preferred one, though slower", "a", []Source{answering("a", 60*time.Millisecond, made(true, "x"), nil), answering("b", 0, made(true, "y"), nil)}},
		{"timed before plain", "b", []Source{answering("a", 0, made(false, "x"), nil), answering("b", 40*time.Millisecond, made(true, "y"), nil)}},
		{"a hanging one is not waited out", "b", []Source{answering("a", time.Hour, made(true, "x"), nil), answering("b", 0, made(true, "y"), nil)}},
		{"a broken one is passed over", "b", []Source{answering("a", 0, Lyrics{}, down), answering("b", 20*time.Millisecond, made(false, "y"), nil)}},
		{"words past the song's end are another's", "b", []Source{answering("a", 0, Lyrics{Synced: true, Lines: []Line{{At: 400, Text: "x"}}}, nil), answering("b", 10*time.Millisecond, made(true, "y"), nil)}},
		{"a notice that there are none is not words", "b", []Source{answering("a", 0, made(true, "纯音乐，请欣赏"), nil), answering("b", 10*time.Millisecond, made(true, "y"), nil)}},
	} {
		start := time.Now()
		got, from, err := Best(context.Background(), q, c.sources)
		if from != c.want || len(got.Lines) != 1 || err != nil {
			t.Errorf("%s: from %q, %v", c.name, from, err)
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: took %v", c.name, took)
		}
	}
	if _, from, err := Best(context.Background(), q, []Source{answering("a", 0, Lyrics{}, down)}); from != "" || err == nil {
		t.Error("a failure was not told")
	}
	if _, from, err := Best(context.Background(), q, []Source{answering("a", 0, Lyrics{}, nil)}); from != "" || err != nil {
		t.Error("having none is not a failure")
	}
}

// krc scrambles text as KuGou does.
func krc(text string) string {
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	_, _ = w.Write([]byte(text))
	_ = w.Close()
	body := packed.Bytes()
	for i := range body {
		body[i] ^= krcKey[i%len(krcKey)]
	}
	return base64.StdEncoding.EncodeToString(append([]byte("krc1"), body...))
}

func TestEachServiceIsRead(t *testing.T) {
	q := Query{Title: "Song (Remastered)", Artist: "Singer, Friend", Video: "abcdefghijk", Seconds: 100}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/broken/v2/lyrics/get", strings.HasPrefix(path, "/broken/v1/"):
			http.Error(w, "down", http.StatusServiceUnavailable)
		case path == "/v2/lyrics/get":
			if r.URL.Query().Get("title") != "Song" || r.URL.Query().Get("artist") != "Singer" {
				t.Error("asked as", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"lyrics":[{"time":2500,"syllabus":[{"text":"two "},{"text":"words"}]},{"time":1000,"text":"first"}]}`))
		case path == "/getLyrics":
			_, _ = w.Write([]byte(`{"ttml":"<tt xmlns=\"http://www.w3.org/ns/ttml\" xmlns:ttm=\"http://www.w3.org/ns/ttml#metadata\"><body><div><p begin=\"0:01.500\"><span begin=\"0:01.500\">Hello</span> <span begin=\"0:02\">there</span><span ttm:role=\"x-bg\"><span>(echo)</span></span></p><p begin=\"75.25s\">Again</p></div></body></tt>"}`))
		case path == "/api/v3/search/song":
			_, _ = w.Write([]byte(`{"data":{"info":[{"hash":"other","duration":100,"songname":"Song","singername":"Somebody Else"},{"hash":"right","duration":101,"songname":"Song","singername":"Singer"}]}}`))
		case path == "/search":
			if r.URL.Query().Get("hash") != "right" {
				t.Error("the wrong recording:", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"candidates":[{"id":"7","accesskey":"k"}]}`))
		case path == "/download":
			_, _ = w.Write([]byte(`{"content":"` + krc("[ar:Singer]\n[0,500]<0,500,0>Singer - Song\n[900,500]<0,500,0>作词：Someone\n[2000,900]<0,400,0>real <400,500,0>words") + `"}`))
		case path == "/v1/abcdefghijk":
			_, _ = w.Write([]byte(`{"type":"success","data":[{"durationSeconds":300,"syncedLyrics":"[00:01.00]wrong"},{"durationSeconds":100,"syncedLyrics":"[00:03.00]simple"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	hosts := Hosts{
		LRCLIB: server.URL, BetterLyrics: server.URL, KuGouSongs: server.URL, KuGouLyrics: server.URL,
		LyricsPlus: []string{server.URL + "/broken", server.URL}, SimpMusic: []string{server.URL + "/broken", server.URL},
	}
	want := map[string][]Line{
		"LyricsPlus":   {{At: 1, Text: "first"}, {At: 2.5, Text: "two words"}},
		"BetterLyrics": {{At: 1.5, Text: "Hello there"}, {At: 75.25, Text: "Again"}},
		"KuGou":        {{At: 2, Text: "real words"}},
		"SimpMusic":    {{At: 3, Text: "simple"}},
		"LRCLIB":       nil,
	}
	for _, source := range hosts.Sources(server.Client()) {
		got, err := source.Get(context.Background(), q)
		if err != nil {
			t.Error(source.Name, err)
		}
		got = q.clean(got)
		if len(got.Lines) != len(want[source.Name]) {
			t.Errorf("%s: %+v", source.Name, got.Lines)
			continue
		}
		for i, line := range want[source.Name] {
			if got.Lines[i].At != line.At || got.Lines[i].Text != line.Text {
				t.Errorf("%s line %d: %+v", source.Name, i, got.Lines[i])
			}
		}
	}
}
