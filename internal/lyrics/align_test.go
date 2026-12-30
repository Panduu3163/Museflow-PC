package lyrics

import (
	"context"
	"math"
	"testing"
)

const video = "[00:02.00]അവളുടെ കരിമഷി\n[00:05.00]മിഴികളിൽ നിറയുന്ന\n[00:08.00]മറുപടി പറയുവാൻ\n[00:11.00]നിന്റെ നുണക്കുഴി\n[00:14.00]കാറ്റിൻ തൂവൽ പോലെ\n[00:17.00]അവളുടെ കരിമഷി"

// late is the same song timed seven seconds later, in English letters and word
// by word, as another recording of it would be.
func late() Lyrics {
	return moved(Parse("[00:02.00]<00:02.00>Avalude <00:03.00>karimashi<00:04.00>\n"+
		"[00:05.00]<00:05.00>Mizhikalil <00:06.00>nirayunna<00:07.00>\n"+
		"[00:08.00]<00:08.00>Marupadi <00:09.00>parayuvaan<00:10.00>\n"+
		"[00:11.00]<00:11.00>Ninte <00:12.00>nunakkuzhi<00:13.00>\n"+
		"[00:14.00]Kaattin thooval pole\n[00:17.00]Avalude karimashi"), -7.3)
}

func TestWordsAreMovedToFitTheVideo(t *testing.T) {
	by, ok := offset(Parse(video), late())
	if !ok || math.Abs(by-7.3) > 0.05 {
		t.Fatalf("offset %v %v", by, ok)
	}
	exact := answering("YouTube Music", 0, Parse(video), nil)
	exact.Exact = true
	got, from, err := Best(context.Background(), Query{Title: "Song", Artist: "Singer"},
		[]Source{answering("other", 0, late(), nil), exact})
	if err != nil || from != "other" || !got.Timed() {
		t.Fatalf("chose %q %v %v", from, got.Timed(), err)
	}
	if math.Abs(got.Lines[0].At-2) > 0.05 || math.Abs(got.Lines[0].Words[1].At-3) > 0.05 {
		t.Fatalf("not moved: %+v", got.Lines[0])
	}
	// Words of another song are not forced to fit: the video's own are shown.
	other := Parse("[00:01.00]<00:01.00>nothing <00:02.00>alike<00:03.00>\n[00:04.00]at all here\n[00:07.00]not one line\n[00:09.00]in common")
	got, from, _ = Best(context.Background(), Query{Title: "Song", Artist: "Singer"},
		[]Source{answering("other", 0, other, nil), exact})
	if from != "YouTube Music" || got.Lines[0].At != 2 {
		t.Fatalf("chose %q", from)
	}
}

func TestTheTimesMostSourcesAgreeOnAreBelieved(t *testing.T) {
	got, from, err := Best(context.Background(), Query{Title: "Song", Artist: "Singer"}, []Source{
		answering("odd", 0, late(), nil), answering("one", 0, Parse(video), nil), answering("two", 0, Parse(video), nil)})
	if err != nil || from != "one" || got.Lines[0].At != 2 {
		t.Fatalf("chose %q at %v, %v", from, got.Lines[0].At, err)
	}
}
