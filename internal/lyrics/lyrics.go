// Package lyrics finds a song's words: a .lrc or .txt file beside it, or the
// lyrics tag inside it.
package lyrics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"museflow/internal/proc"
)

// Line is one line of a song. At is in seconds, or negative when the words
// are not timed.
type Line struct {
	At   float64
	Text string
	// Words are the line's words with their own times, where a source gives
	// them.
	Words []Word
}

// Lyrics are a song's lines; Synced says that they are timed.
type Lyrics struct {
	Lines  []Line
	Synced bool
}

// Larger files are not lyrics.
const limit = 256 << 10

var (
	stamp  = regexp.MustCompile(`^\[(\d{1,3}):(\d{1,2}(?:[.:]\d{1,3})?)\]`)
	word   = regexp.MustCompile(`<\d{1,3}:\d{1,2}(?:\.\d{1,3})?>`)
	header = regexp.MustCompile(`^\[([a-zA-Z#]+):(.*)\]$`)
)

// Parse reads LRC, or plain text when there are no time stamps.
func Parse(text string) Lyrics {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r", ""), "\ufeff")
	var timed, plain []Line
	offset := 0.0
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)
		if m := header.FindStringSubmatch(line); m != nil {
			if strings.EqualFold(m[1], "offset") {
				ms, _ := strconv.ParseFloat(strings.TrimSpace(m[2]), 64)
				offset = ms / 1000
			}
			continue
		}
		var at []float64
		for {
			m := stamp.FindStringSubmatch(line)
			if m == nil {
				break
			}
			minutes, _ := strconv.Atoi(m[1])
			seconds, _ := strconv.ParseFloat(strings.Replace(m[2], ":", ".", 1), 64)
			at = append(at, float64(minutes*60)+seconds)
			line = strings.TrimSpace(line[len(m[0]):])
		}
		// A line repeated at several times can keep word times only once, so
		// none.
		var words []Word
		if len(at) == 1 {
			words = taggedWords(line)
		}
		line = strings.TrimSpace(word.ReplaceAllString(line, ""))
		for _, t := range at {
			timed = append(timed, Line{At: t, Text: line, Words: words})
		}
		if len(at) == 0 {
			plain = append(plain, Line{At: -1, Text: line})
		}
	}
	if len(timed) > 0 {
		// A positive offset makes the words come sooner.
		for i := range timed {
			timed[i].At = max(0, timed[i].At-offset)
			for j := range timed[i].Words {
				w := &timed[i].Words[j]
				w.At = max(0, w.At-offset)
				if w.End > 0 {
					w.End = max(0, w.End-offset)
				}
			}
		}
		slices.SortStableFunc(timed, func(x, y Line) int { return cmp.Compare(x.At, y.At) })
		out := Lyrics{Lines: timed, Synced: true}
		tidy(&out)
		return decoded(out)
	}
	for len(plain) > 0 && plain[0].Text == "" {
		plain = plain[1:]
	}
	for len(plain) > 0 && plain[len(plain)-1].Text == "" {
		plain = plain[:len(plain)-1]
	}
	return decoded(Lyrics{Lines: plain})
}

// decoded writes out the characters some services send as a web page would
// hold them, as in I&apos;m.
func decoded(l Lyrics) Lyrics {
	for i := range l.Lines {
		line := &l.Lines[i]
		line.Text = html.UnescapeString(line.Text)
		for j := range line.Words {
			line.Words[j].Text = html.UnescapeString(line.Words[j].Text)
		}
	}
	return l
}

// At is the index of the line being sung, or -1 before the first.
func (l Lyrics) At(seconds float64) int {
	if !l.Synced {
		return -1
	}
	i, _ := slices.BinarySearchFunc(l.Lines, seconds, func(line Line, s float64) int {
		if line.At <= s {
			return -1
		}
		return 1
	})
	return i - 1
}

// Beside reads the .lrc or .txt file named like the track.
func Beside(track string) (Lyrics, bool) {
	base := strings.TrimSuffix(track, filepath.Ext(track))
	for _, ext := range []string{".lrc", ".txt"} {
		f, err := os.Open(base + ext)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		f.Close()
		if err != nil || len(data) > limit {
			continue
		}
		if l := Parse(string(data)); len(l.Lines) > 0 {
			return l, true
		}
	}
	return Lyrics{}, false
}

// Embedded reads the lyrics tag of the file with ffprobe.
func Embedded(ctx context.Context, ffprobe, track string) (Lyrics, bool) {
	args := []string{"-v", "error", "-show_entries", "format_tags:stream_tags", "-of", "json"}
	out, err := proc.Command(ctx, ffprobe, append(append(args, proc.Allow(track)...), track)...).Output()
	if err != nil {
		return Lyrics{}, false
	}
	type tags struct {
		Tags map[string]string `json:"tags"`
	}
	var probe struct {
		Format  tags   `json:"format"`
		Streams []tags `json:"streams"`
	}
	if json.Unmarshal(out, &probe) != nil {
		return Lyrics{}, false
	}
	for _, set := range append([]tags{probe.Format}, probe.Streams...) {
		for key, value := range set.Tags {
			key = strings.ToLower(key)
			if !strings.HasPrefix(key, "lyrics") && !strings.HasPrefix(key, "unsyncedlyrics") {
				continue
			}
			if l := Parse(value); len(l.Lines) > 0 {
				return l, true
			}
		}
	}
	return Lyrics{}, false
}

// LRC writes the lines back in the file format, for keeping.
func (l Lyrics) LRC() string {
	var out strings.Builder
	for _, line := range l.Lines {
		if l.Synced {
			minutes := int(line.At) / 60
			fmt.Fprintf(&out, "[%02d:%05.2f]", minutes, line.At-float64(minutes*60))
		}
		if l.Synced && len(line.Words) > 0 {
			out.WriteString(taggedLine(line.Words))
		} else {
			out.WriteString(line.Text)
		}
		out.WriteByte('\n')
	}
	return out.String()
}
