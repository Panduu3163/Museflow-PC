package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Playback details say where the song playing comes from and how it was found,
// so that a refusal can be traced without reading the log. The audio's address
// is left out: it carries this PC's internet address.

// saverKbps is the cap when saving data.
const saverKbps = 80

// qualities are the audio asked for, and the most bits a second it may have.
var qualities = []struct {
	key, name string
	kbps      int
}{
	{"", "Best", 0}, {"medium", "Medium", 135}, {"saver", "Data saver", saverKbps}, {"low", "Lowest", 55},
}

func kbpsFor(quality string) int {
	for _, q := range qualities {
		if q.key == quality {
			return q.kbps
		}
	}
	return 0
}

// applyQuality tells the catalogue which audio to ask for. Addresses got under
// the old choice are dropped.
func (a *App) applyQuality() {
	q, ok := a.yt.(interface{ SetQuality(int) })
	if !ok {
		return
	}
	q.SetQuality(kbpsFor(a.lib.Settings().Quality))
	a.streams = map[string]ytm.Stream{}
}

// traced keeps how a song's address was found.
func (a *App) traced(video string, s ytm.Stream) {
	if a.traces == nil {
		a.traces = map[string]ytm.Stream{}
	}
	s.URL = ""
	a.traces[video] = s
}

// troubled keeps the last thing that went wrong with a song.
func (a *App) troubled(video string, err error) {
	if video == "" || err == nil {
		return
	}
	if a.problems == nil {
		a.problems = map[string]string{}
	}
	a.problems[video] = err.Error()
}

// comesFrom names where the audio being played is read from.
func (a *App) comesFrom(t library.Track, source string) string {
	switch {
	case t.Video == "":
		return "A file on this PC"
	case source == t.File:
		return "Your download"
	case source == a.copies[t.Video]:
		return "A copy fetched after a problem"
	case a.kept != nil && filepath.Dir(source) == a.kept.Dir():
		return "A copy kept on this PC"
	}
	return "The internet"
}

type detail struct{ name, value string }

// codec names the kind of audio playing and, for a stream, its bit rate.
func (a *App) codec() string {
	t, ok := a.track(a.current)
	if !ok || a.playingSource == "" {
		return ""
	}
	if a.playingFrom == "The internet" {
		found := a.traces[t.Video]
		name := codecName(found.Format)
		if name == "" || found.Bitrate <= 0 {
			return name
		}
		return name + " · " + itoa((found.Bitrate+500)/1000) + " kbps"
	}
	return codecName(strings.ToLower(filepath.Ext(a.playingSource)))
}

// codecName reads a stream's type, such as audio/webm; codecs="opus", or a
// file's ending.
func codecName(kind string) string {
	switch {
	case kind == "":
		return ""
	case strings.Contains(kind, "opus"), strings.HasSuffix(kind, "webm"):
		return "OPUS"
	case strings.Contains(kind, "mp4"), kind == ".m4a", kind == ".aac":
		return "AAC"
	case strings.HasPrefix(kind, "."):
		return strings.ToUpper(kind[1:])
	}
	return ""
}

// playbackDetails are the rows about the song playing.
func (a *App) playbackDetails() (string, []detail) {
	t, ok := a.track(a.current)
	if !ok {
		return "", nil
	}
	rows := []detail{{"Playing from", a.playingFrom}}
	found, traced := a.traces[t.Video]
	if t.Video != "" && traced && a.playingFrom == "The internet" {
		rows = append(rows, detail{"Address found by", found.Source})
		if found.Client != "" {
			rows = append(rows, detail{"Asked as", found.Client + " player"})
		}
		if found.Format != "" {
			rows = append(rows, detail{"Format", strings.TrimPrefix(found.Format, "audio/")})
		}
		if found.Bitrate > 0 {
			rows = append(rows, detail{"Bit rate", itoa(found.Bitrate/1000) + " kbps"})
		}
		if found.Tries > 1 {
			rows = append(rows, detail{"Visitor IDs tried", itoa(found.Tries)})
		}
		if found.Took > 0 {
			rows = append(rows, detail{"Found in", fmt.Sprintf("%.1f s", found.Took.Seconds())})
		}
	}
	if t.Video != "" {
		rows = append(rows, detail{"Song ID", t.Video})
		if problem := a.problems[t.Video]; problem != "" {
			rows = append(rows, detail{"Last problem", problem})
		}
	}
	return t.Title, rows
}

func (a *App) detailsDialog(c *ui.Context, s theme.Scheme) {
	panel := ui.Modal(c, &a.details.open, func() {
		title, rows := a.playbackDetails()
		ui.Column(c.Key("details")).Width(460).Gap(12).Padding(22).Children(func() {
			line(c, "Playback details", 19, 800, s.OnSurface)
			if len(rows) == 0 {
				text(c, "Nothing is playing.", 13.5, 500, s.OnSurfaceVariant)
			} else {
				line(c, title, 14, 700, s.OnSurfaceVariant)
			}
			var copied strings.Builder
			for i, row := range rows {
				fmt.Fprintf(&copied, "%s: %s\n", row.name, row.value)
				ui.Row(c.Key("detail-" + itoa(i))).Gap(14).AlignItems(ui.Start).Children(func() {
					line(c, row.name, 13, 600, s.OnSurfaceVariant).Width(130).Shrink(0)
					text(c, row.value, 13, 700, s.OnSurface).Grow(1).MinWidth(0).MaxLines(4)
				})
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if len(rows) > 0 && button(c, "details-copy", "Copy", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
					c.WriteClipboard(title + "\n" + copied.String())
					a.say("Copied")
				}
				if button(c, "details-done", "Done", nil, s.Primary, s.OnPrimary).Clicked() {
					a.details.open = false
				}
			})
		})
	})
	panel.Label("Playback details").Background(s.SurfaceLow).Radius(theme.RadiusXL)
}
