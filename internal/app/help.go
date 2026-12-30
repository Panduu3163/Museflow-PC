package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/proc"
	"museflow/internal/theme"
)

// What helps when something is wrong: the helper programs' versions, the log,
// and the facts a report needs. Nothing is sent anywhere.

type help struct {
	// ffmpeg is its version, asked for once; systemTool is a yt-dlp found on
	// the PATH.
	ffmpeg     string
	asked      bool
	systemTool string
}

// lookAtTools finds out what the About page shows about ffmpeg.
func (a *App) lookAtTools() {
	if a.help.asked || a.ffmpeg == "" {
		return
	}
	a.help.asked = true
	ffmpeg := a.ffmpeg
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, err := proc.Command(ctx, ffmpeg, "-version").Output()
		systemTool, _ := exec.LookPath("yt-dlp")
		a.update(func() {
			a.help.systemTool = systemTool
			if err == nil {
				a.help.ffmpeg = ffmpegVersion(string(out))
			}
		})
	})
}

// ffmpegVersion reads "ffmpeg version 7.1-full …" down to "7.1".
func ffmpegVersion(out string) string {
	words := strings.Fields(out)
	if len(words) < 3 || words[1] != "version" {
		return ""
	}
	version, _, _ := strings.Cut(strings.TrimPrefix(words[2], "n"), "-")
	return version
}

// report is what a bug report needs, with nothing about the user or their
// music in it.
func (a *App) report() string {
	tool := a.tool.version
	if tool == "" {
		tool = "not found"
	}
	ffmpeg := a.help.ffmpeg
	if ffmpeg == "" {
		ffmpeg = "not found"
	}
	return "MuseFlow for PC\nSystem: " + runtime.GOOS + "/" + runtime.GOARCH + "\nyt-dlp: " + tool + "\nffmpeg: " + ffmpeg + "\n"
}

func (a *App) openLogs() {
	if a.libraryFile == "" || a.openPath == nil {
		return
	}
	if err := a.openPath(filepath.Dir(a.libraryFile)); err != nil {
		a.say(err.Error())
	}
}

func (a *App) helpCard(c *ui.Context, s theme.Scheme) {
	a.lookAtTools()
	if a.help.ffmpeg != "" {
		line(c, "ffmpeg "+a.help.ffmpeg+" decodes the audio.", 12.5, 600, s.OnSurfaceVariant)
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if button(c, "logs-open", "Open the log folder", icons.FolderOpen, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.openLogs()
		}
		if button(c, "report-copy", "Copy details for a report", icons.ListPlus, s.SurfaceHighest, s.OnSurface).Clicked() {
			c.WriteClipboard(a.report())
			a.say("Copied")
		}
	})
}

// historyCard is the listening history's part of the settings.
func (a *App) historyCard(c *ui.Context, s theme.Scheme) {
	n, _ := a.lib.HistoryInfo()
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		line(c, count(n, "play", "plays")+" kept on this PC.", 12.5, 600, s.OnSurfaceVariant).Grow(1)
		if button(c, "history-stats", "Show stats", icons.ChartBar, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.openStats(false)
		}
		if n > 0 && button(c, "history-clear", "Clear history", icons.Trash, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.ask("Clear history?", "Play counts, Top 50, Recent and your stats start empty again. This cannot be undone.", "Clear", "", false, func(string) {
				a.lib.ClearHistory()
				a.changed()
			})
		}
	})
}
