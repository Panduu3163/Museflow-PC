package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOnlineTakesOnlyTheRightRecording(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/get") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`[
			{"trackName":"Another Song","artistName":"The Band","duration":200,"syncedLyrics":"[00:01.00]wrong song"},
			{"trackName":"Harbour","artistName":"The Band","duration":320,"syncedLyrics":"[00:01.00]wrong length"},
			{"trackName":"Harbour","artistName":"The Band","duration":201,"plainLyrics":"plain words"},
			{"trackName":"Harbour (Remastered)","artistName":"The Band & Friends","duration":199,"syncedLyrics":"[00:02.00]right words"}]`))
	}))
	defer server.Close()
	got, err := Online(context.Background(), server.Client(), server.URL, "Harbour (feat. Someone)", "The Band, Other", 200)
	if err != nil || !got.Synced || got.Lines[0].Text != "right words" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if round := Parse(got.LRC()); len(round.Lines) != 1 || round.Lines[0].At != got.Lines[0].At || round.Lines[0].Text != got.Lines[0].Text {
		t.Fatalf("kept as %q", got.LRC())
	}
	none, err := Online(context.Background(), server.Client(), server.URL, "Missing", "Nobody", 100)
	if err != nil || len(none.Lines) != 0 {
		t.Fatalf("got %+v, %v", none, err)
	}
}

// Asks the real service about a well-known song. Set MUSEFLOW_ONLINE_TEST=1.
func TestLiveLyrics(t *testing.T) {
	if os.Getenv("MUSEFLOW_ONLINE_TEST") == "" {
		t.Skip("set MUSEFLOW_ONLINE_TEST=1 to ask LRCLIB")
	}
	got, err := Online(context.Background(), &http.Client{Timeout: 20 * time.Second}, Service, "Get Lucky", "Daft Punk, Pharrell Williams", 369)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d lines, timed: %v", len(got.Lines), got.Synced)
	if len(got.Lines) < 10 || !got.Synced {
		t.Error("expected timed words")
	}
}
