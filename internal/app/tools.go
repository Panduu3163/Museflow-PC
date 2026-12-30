package app

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/theme"
	"museflow/internal/toolup"
)

// yt-dlp stands behind the direct request for a song, and YouTube changes often
// enough that an old one stops working. The copy beside the app is compared with
// the newest release once a day, and replaced when asked.

const (
	toolEvery = 24 * time.Hour
	toolOld   = 60 * 24 * time.Hour
)

type toolState struct {
	// path is the copy the app looks after, or "": one installed elsewhere is
	// its owner's to update.
	path    string
	source  toolup.Source
	client  *http.Client
	version string
	latest  toolup.Release
	busy    string // what is being done, to say so
	problem string
	told    bool
}

// ownCopy is path when it lies in the program's own folder.
func ownCopy(path, program string) string {
	if path == "" || program == "" {
		return ""
	}
	rel, err := filepath.Rel(filepath.Dir(program), path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return ""
	}
	return path
}

// writableCopy is path when it lies in one of the folders of places and can be
// replaced there. A package installs the program where only the system may
// write, and there is nothing to look after in that.
func writableCopy(path string, places ...string) string {
	for _, place := range places {
		if ownCopy(path, place) == "" {
			continue
		}
		probe, err := os.CreateTemp(filepath.Dir(path), ".write-*")
		if err != nil {
			return ""
		}
		probe.Close()
		_ = os.Remove(probe.Name())
		return path
	}
	return ""
}

// checkTool finds out the version here and, once a day or when asked, the
// newest.
func (a *App) checkTool(asked bool) {
	t := &a.tool
	st := a.lib.Settings()
	due := asked || time.Since(st.ToolChecked) >= toolEvery
	if t.path == "" || t.busy != "" || st.Offline || !due && t.version != "" {
		return
	}
	t.busy, t.problem = "Checking…", ""
	path, source, client := t.path, t.source, t.client
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		version, err := toolup.Installed(ctx, path)
		var latest toolup.Release
		if err == nil && due {
			latest, err = source.Latest(ctx, client)
		}
		a.update(func() {
			t.busy, t.version = "", version
			if err != nil {
				log.Printf("checking yt-dlp: %v", err)
				t.problem = err.Error()
				return
			}
			if !due {
				return
			}
			t.latest = latest
			now := a.lib.Settings()
			now.ToolChecked = time.Now()
			a.lib.SetSettings(now)
			a.save()
			a.newerTool()
		})
	})
}

// newerTool acts on a release later than the one here.
func (a *App) newerTool() {
	t := &a.tool
	if !toolup.Newer(t.latest.Version, t.version) {
		return
	}
	if a.lib.Settings().ToolAuto {
		a.updateTool()
		return
	}
	if !t.told {
		t.told = true
		a.say("A newer yt-dlp is out. Update it in Settings, under Playback.")
	}
}

// updateTool installs the newest release found.
func (a *App) updateTool() {
	t := &a.tool
	if t.path == "" || t.busy != "" || !toolup.Newer(t.latest.Version, t.version) || a.lib.Settings().Offline {
		return
	}
	t.busy, t.problem = "Updating…", ""
	path, release, client := t.path, t.latest, t.client
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := toolup.Install(ctx, client, release, path)
		var version string
		if err == nil {
			version, err = toolup.Installed(ctx, path)
		}
		a.update(func() {
			t.busy = ""
			if err != nil {
				log.Printf("updating yt-dlp: %v", err)
				t.problem = err.Error()
				a.say("yt-dlp was not updated: " + err.Error())
				return
			}
			t.version = version
			a.say("yt-dlp is now " + version)
		})
	})
}

// toolNote says how yt-dlp stands.
func (a *App) toolNote() string {
	t := &a.tool
	switch {
	case t.busy != "":
		return t.busy
	case t.version == "":
		return "Not checked yet."
	case toolup.Newer(t.latest.Version, t.version):
		return "Version " + t.version + ". A newer one, " + t.latest.Version + ", is out."
	case t.latest.Version != "":
		return "Version " + t.version + ", the newest."
	case toolup.Age(t.version, time.Now()) > toolOld:
		return "Version " + t.version + ", over two months old. Check for a newer one."
	}
	return "Version " + t.version + "."
}

func (a *App) toolSettings(c *ui.Context, s theme.Scheme) {
	t := &a.tool
	text(c, a.toolNote(), 13, 600, s.OnSurface)
	if t.problem != "" {
		text(c, capitalised(t.problem)+".", 12.5, 500, s.OnSurfaceVariant)
	}
	ui.Row(c).Gap(8).Children(func() {
		if button(c, "tool-check", "Check now", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.checkTool(true)
		}
		if t.busy == "" && toolup.Newer(t.latest.Version, t.version) && button(c, "tool-update", "Update yt-dlp", nil, s.Primary, s.OnPrimary).Clicked() {
			a.updateTool()
		}
	})
}
