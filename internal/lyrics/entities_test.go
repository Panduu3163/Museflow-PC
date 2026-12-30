package lyrics

import (
	"context"
	"testing"
)

func TestWebPageCharactersAreWrittenOut(t *testing.T) {
	// As saved from a service that sent them so, with word times.
	l := Parse("[00:01.00]<00:01.00>grace&apos; <00:02.00>I&#39;m <00:03.00>&quot;found&quot; &amp; free<00:04.00>")
	if got := l.Lines[0].Text; got != `grace' I'm "found" & free` {
		t.Fatalf("read as %q", got)
	}
	joined := ""
	for _, w := range l.Lines[0].Words {
		joined += w.Text
	}
	if joined != l.Lines[0].Text {
		t.Fatalf("the words make %q", joined)
	}
	// And from a service whose lines are not LRC.
	source := Source{Name: "one", Get: func(context.Context, Query) (Lyrics, error) {
		return Lyrics{Synced: true, Lines: []Line{{At: 1, Text: "I&apos;m"}, {At: 2, Text: "here"}, {At: 3, Text: "now"}}}, nil
	}}
	got, _, err := Best(context.Background(), Query{Title: "Song", Artist: "Singer"}, []Source{source})
	if err != nil || len(got.Lines) == 0 || got.Lines[0].Text != "I'm" {
		t.Fatal(got, err)
	}
}
