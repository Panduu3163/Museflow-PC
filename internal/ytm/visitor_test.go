package ytm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type answers func(*http.Request) (int, string)

func (f answers) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := f(r)
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// YouTube as it behaves towards a limited visitor: the first megabyte is
// granted, so only asking for the whole song shows the refusal.
func limiting(limited int) (*Client, *int) {
	c, visitors := New(), 0
	transport := answers(func(r *http.Request) (int, string) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/visitor_id"):
			visitors++
			return 200, `{"responseContext":{"visitorData":"v` + strconv.Itoa(visitors) + `"}}`
		case strings.HasSuffix(r.URL.Path, "/player"):
			who := r.Header.Get("X-Goog-Visitor-Id")
			return 200, `{"responseContext":{"visitorData":"` + who + `"},"playabilityStatus":{"status":"OK"},"streamingData":{"adaptiveFormats":[
				{"mimeType":"audio/webm","bitrate":1,"contentLength":"3000000","url":"https://a.googlevideo.com/x?who=` + who + `"}]}}`
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Query().Get("who"), "v"))
		var from int
		var to string
		fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%s", &from, &to)
		if n <= limited && (to == "" || from >= 1<<20) {
			return 403, ""
		}
		return 206, "x"
	})
	c.api.Transport, c.http.Transport = transport, transport
	return c, &visitors
}

// When no visitor will do, yt-dlp is asked, and its address is tried whole
// before it is believed.
func TestYtdlpStandsInAndItsAddressIsChecked(t *testing.T) {
	c, _ := limiting(1000)
	c.Ytdlp = "yt-dlp"
	var asked []string
	answer := []string{"v1", "v2000"} // limited, then not
	c.run = func(_ context.Context, args ...string) ([]byte, error) {
		asked = append(asked, strings.Join(args, " "))
		return []byte("https://a.googlevideo.com/x?clen=3000000&who=" + answer[len(asked)-1] + "\n"), nil
	}
	s, err := c.Stream(context.Background(), "abc")
	if err != nil || !strings.HasSuffix(s.URL, "who=v2000") || len(asked) != 2 {
		t.Fatal(s.URL, len(asked), err)
	}
	if !strings.Contains(asked[0], "player_client=visionos") || !strings.Contains(asked[1], "player_client=visionos") {
		t.Fatal("a new visitor is tried as the same player first", asked)
	}

	// Refused each time, it lets yt-dlp choose once and then gives up.
	asked, answer = nil, []string{"v1", "v1", "v1", "v1"}
	if _, err := c.Stream(context.Background(), "abc"); err == nil || len(asked) != 4 || strings.Contains(asked[3], "player_client") {
		t.Fatal(len(asked), err)
	}
}

// A bot check is an answer, not something to try again.
func TestABotCheckEndsTheTrying(t *testing.T) {
	c, _ := limiting(1000)
	c.Ytdlp = "yt-dlp"
	asked := 0
	c.run = func(context.Context, ...string) ([]byte, error) {
		asked++
		return nil, errors.New("Sign in to confirm you're not a bot")
	}
	if _, err := c.Stream(context.Background(), "abc"); err == nil || asked != 1 {
		t.Fatal(asked, err)
	}
}

func TestALimitedVisitorIsExchangedForAnother(t *testing.T) {
	c, visitors := limiting(2)
	s, err := c.Stream(context.Background(), "abc")
	if err != nil || !strings.HasSuffix(s.URL, "who=v3") || *visitors != 3 {
		t.Fatal(s.URL, *visitors, err)
	}
	// The good one is kept for the songs after.
	if _, err := c.Stream(context.Background(), "def"); err != nil || *visitors != 3 {
		t.Fatal(*visitors, err)
	}

	c, visitors = limiting(1000)
	if _, err := c.Stream(context.Background(), "abc"); err == nil || !strings.Contains(err.Error(), "403") || *visitors != 8 {
		t.Fatal("it must give up, and say why", *visitors, err)
	}
}

func TestTheQualityAskedForIsGiven(t *testing.T) {
	c, _ := limiting(0)
	usual := c.api.Transport.(answers)
	c.api.Transport = answers(func(r *http.Request) (int, string) {
		if !strings.HasSuffix(r.URL.Path, "/player") {
			return usual(r)
		}
		var formats []string
		for _, rate := range []int{50000, 70000, 135000} {
			n := strconv.Itoa(rate)
			formats = append(formats, `{"mimeType":"audio/webm; codecs=\"opus\"","bitrate":`+n+`,"contentLength":"9","url":"https://a.googlevideo.com/x?who=v9&rate=`+n+`"}`)
		}
		return 200, `{"playabilityStatus":{"status":"OK"},"streamingData":{"adaptiveFormats":[` + strings.Join(formats, ",") + `]}}`
	})
	for cap, want := range map[int]int{0: 135000, 80: 70000, 20: 50000} {
		c.SetQuality(cap)
		s, err := c.Stream(context.Background(), "abc")
		if err != nil || s.Bitrate != want || s.Format != "audio/webm" || s.Source != "Direct" || s.Tries != 1 {
			t.Fatal(cap, s.Bitrate, s.Format, err)
		}
	}
}
