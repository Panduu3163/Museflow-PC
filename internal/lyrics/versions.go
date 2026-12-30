package lyrics

// A remix, a live take or a slowed copy is another recording: its words may be
// the same, but their times are not.

import (
	"regexp"
	"slices"
	"strings"
)

var versionWord = regexp.MustCompile(`(?i)\b(live|remix|acoustic|instrumental|karaoke|slowed|reverb|sped up|nightcore|demo|cover|extended|lofi|lo-fi|mashup)\b`)

// versions are the words of a title that say which recording it is, sorted.
func versions(title string) []string {
	var out []string
	for _, v := range versionWord.FindAllString(strings.ToLower(title), -1) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

// versionedTitle is the main title followed by the version words that were cut
// off with the rest.
func versionedTitle(title string) string {
	out := mainTitle(title)
	for _, v := range versions(title) {
		if !slices.Contains(versions(out), v) {
			out += " (" + v + ")"
		}
	}
	return out
}
