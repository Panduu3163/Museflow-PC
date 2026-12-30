package lyrics

import (
	"slices"
	"testing"
)

func TestWordTimesAreReadFromEverySource(t *testing.T) {
	want := []Word{{At: 1, End: 1.4, Text: "Hello "}, {At: 1.6, End: 3, Text: "there"}}
	check := func(source string, l Lyrics) {
		t.Helper()
		if !l.Timed() || len(l.Lines) == 0 || l.Lines[0].Text != "Hello there" {
			t.Fatalf("%s: %+v", source, l)
		}
		got := l.Lines[0].Words
		near := func(a, b float64) bool { return a-b < 0.001 && b-a < 0.001 }
		if len(got) != 2 || got[0].Text != want[0].Text || got[1].Text != want[1].Text ||
			!near(got[0].At, 1) || !near(got[0].End, 1.4) || !near(got[1].At, 1.6) || !near(got[1].End, 3) {
			t.Fatalf("%s: %+v", source, got)
		}
	}
	enhanced := Parse("[00:01.00]<00:01.00>Hello <00:01.40><00:01.60>there<00:03.00>\n[00:04.00]next")
	check("enhanced LRC", enhanced)
	// What is kept on disk reads back the same.
	check("kept copy", Parse(enhanced.LRC()))

	ttml, err := parseTTML(`<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><body><div>
		<p begin="0:01.000" end="0:03.000">
			<span begin="1.0" end="1.4">Hello</span> <span begin="1.6" end="3.0">there</span>
			<span ttm:role="x-bg"><span begin="2" end="3">(echo)</span></span>
		</p></div></body></tt>`)
	if err != nil {
		t.Fatal(err)
	}
	check("TTML", ttml)

	check("KuGou", parseKRC("[1000,2000]<0,400,0>Hello <600,1400,0>there", "Song"))

	// A last word with no end stops well before a long break.
	open := Parse("[00:01.00]<00:01.00>Hello <00:01.50>there\n[00:30.00]later")
	words := open.Lines[0].Words
	if len(words) != 2 || words[1].End <= 1.5 || words[1].End > 4 {
		t.Fatalf("got %+v", words)
	}
	// Words that do not make up the line are not believed.
	bad := Lyrics{Synced: true, Lines: []Line{{At: 1, Text: "something else", Words: slices.Clone(want)}}}
	tidy(&bad)
	if bad.Lines[0].Words != nil {
		t.Fatal("kept words of another line")
	}
}

func TestTimedWordsAreChosenOverTimedLines(t *testing.T) {
	lines := Parse("[00:01.00]Hello there")
	words := Parse("[00:01.00]<00:01.00>Hello <00:01.50>there<00:02.00>")
	sources := []Source{answering("lines", 0, lines, nil), answering("words", 0, words, nil)}
	got, from, err := Best(t.Context(), Query{Title: "Song", Artist: "Singer"}, sources)
	if err != nil || from != "words" || !got.Timed() {
		t.Fatalf("chose %q %+v %v", from, got, err)
	}
}
