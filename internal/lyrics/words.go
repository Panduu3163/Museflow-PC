package lyrics

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Word is one word, or syllable, of a line and when it is sung, in seconds.
// The text keeps the space that follows it, so a line's words read together
// make the line.
type Word struct {
	At, End float64
	Text    string
}

// Timed says whether the words are timed, not only the lines.
func (l Lyrics) Timed() bool {
	return l.Synced && slices.ContainsFunc(l.Lines, func(line Line) bool { return len(line.Words) > 1 })
}

// rank orders answers: timed words, then timed lines, then plain text.
func (l Lyrics) rank() int {
	switch {
	case l.Timed():
		return 2
	case l.Synced:
		return 1
	}
	return 0
}

// tidy keeps a line's words only when they make up the line, and gives an end
// to those that came without one.
func tidy(l *Lyrics) {
	for i := range l.Lines {
		line := &l.Lines[i]
		if len(line.Words) == 0 {
			continue
		}
		words := slices.Clone(line.Words)
		words[0].Text = strings.TrimLeft(words[0].Text, " \t")
		words[len(words)-1].Text = strings.TrimRight(words[len(words)-1].Text, " \t")
		words = slices.DeleteFunc(words, func(w Word) bool { return strings.TrimSpace(w.Text) == "" })
		join := func(with string) string {
			texts := make([]string, len(words))
			for j, w := range words {
				texts[j] = w.Text
			}
			return strings.Join(texts, with)
		}
		switch line.Text {
		case join(""):
		case join(" "):
			for j := range words[:len(words)-1] {
				words[j].Text += " "
			}
		default:
			line.Words = nil
			continue
		}
		next := math.Inf(1)
		if i+1 < len(l.Lines) && l.Lines[i+1].At > line.At {
			next = l.Lines[i+1].At
		}
		for j := range words {
			w := &words[j]
			if w.End > w.At {
				continue
			}
			// A last word with no end must not stretch across a long break.
			switch guess := w.At + 1 + 0.2*float64(utf8.RuneCountInString(w.Text)); {
			case j+1 < len(words) && words[j+1].At > w.At:
				w.End = words[j+1].At
			case min(guess, next) > w.At:
				w.End = min(guess, next)
			default:
				w.End = w.At + 0.5
			}
		}
		line.Words = words
	}
}

// wordTag is a time within a line, as enhanced LRC writes each word's.
var wordTag = regexp.MustCompile(`<(\d{1,3}):(\d{1,2}(?:\.\d{1,3})?)>`)

// taggedWords reads "<00:01.00>Hello <00:01.50>there<00:02.00>": each tag is
// when the text after it starts, and ends the word before it.
func taggedWords(line string) []Word {
	tags := wordTag.FindAllStringSubmatchIndex(line, -1)
	// Words before the first tag have no time, so nor has the line.
	if len(tags) == 0 || strings.TrimSpace(line[:tags[0][0]]) != "" {
		return nil
	}
	var words []Word
	for i, m := range tags {
		minutes, _ := strconv.Atoi(line[m[2]:m[3]])
		seconds, _ := strconv.ParseFloat(line[m[4]:m[5]], 64)
		at := float64(minutes*60) + seconds
		until := len(line)
		if i+1 < len(tags) {
			until = tags[i+1][0]
		}
		text := line[m[1]:until]
		if n := len(words); n > 0 && words[n-1].End == 0 {
			words[n-1].End = at
		}
		if strings.TrimSpace(text) == "" {
			if n := len(words); n > 0 {
				words[n-1].Text += text
			}
			continue
		}
		words = append(words, Word{At: at, Text: text})
	}
	return words
}

func clock(seconds float64) string {
	hundredths := int(math.Round(max(0, seconds) * 100))
	return fmt.Sprintf("%02d:%02d.%02d", hundredths/6000, hundredths/100%60, hundredths%100)
}

// taggedLine writes a line's words back with their times.
func taggedLine(words []Word) string {
	var out strings.Builder
	for i, w := range words {
		out.WriteString("<" + clock(w.At) + ">" + w.Text)
		if i == len(words)-1 || words[i+1].At-w.End > 0.005 {
			out.WriteString("<" + clock(w.End) + ">")
		}
	}
	return out.String()
}
