package lyrics

import (
	"context"
	"sync"
	"testing"
)

func TestARemixIsAskedForAsARemix(t *testing.T) {
	q := Query{Title: "Night Drive (Remix) [Official Video]", Artist: "Singer", Seconds: 200}
	if title, _, _ := q.asked(); title != "Night Drive (remix)" {
		t.Fatalf("asked as %q", title)
	}
	// With nothing for the remix, the plain song's words are taken.
	var mu sync.Mutex // both titles are asked for at once
	var asked []string
	source := Source{Name: "one", Get: func(_ context.Context, q Query) (Lyrics, error) {
		title, _, _ := q.asked()
		mu.Lock()
		asked = append(asked, title)
		mu.Unlock()
		if title == "Night Drive" {
			return Parse("[00:01.00]one\n[00:02.00]two\n[00:03.00]three"), nil
		}
		return Lyrics{}, nil
	}}
	got, from, err := Best(context.Background(), q, []Source{source})
	if err != nil || from != "one" || len(got.Lines) != 3 || len(asked) != 2 {
		t.Fatalf("got %d lines from %q after asking %q, %v", len(got.Lines), from, asked, err)
	}
	// A record of another version is only believed when it is as long.
	r := record{Title: "Night Drive", Artist: "Singer", Duration: 230}
	if r.matches("Night Drive (Live)", "Singer", 200) {
		t.Error("the studio times were taken for a live take")
	}
	r.Duration = 201
	if !r.matches("Night Drive (Remix)", "Singer", 200) {
		t.Error("a record as long was refused")
	}
}
