package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/assets"
	"museflow/internal/icons"
	"museflow/internal/selfupdate"
	"museflow/internal/theme"
)

// A newer MuseFlow is looked for when the app starts and once a day after, as
// on the phone. Nothing is installed without being asked for.

const updateEvery = 24 * time.Hour

type updateState struct {
	// current is the running version, "" when the build does not know it.
	current string
	source  selfupdate.Source
	client  *http.Client
	// installed says the setup program put the app here, so that a newer one
	// can be run over it. folder is where those are fetched to, and launch
	// runs one and ends the app.
	installed bool
	folder    string
	launch    func(setup string) error

	checked  time.Time
	checking bool
	// found is a release newer than this one; its Version is "" when there is
	// none. offered is the version the dialog has already been shown for.
	found   selfupdate.Release
	offered string
	result  string
	problem string
	show    bool

	downloading bool
	done, total int64
	cancel      context.CancelFunc
}

// checkUpdate looks for a newer version: by itself once a day unless that is
// turned off, and whenever asked.
func (a *App) checkUpdate(asked bool) {
	u := &a.upd
	st := a.lib.Settings()
	if u.current == "" || u.checking || u.downloading {
		return
	}
	if st.Offline {
		if asked {
			u.problem = "Turn on “Search and stream from YouTube Music” to check: MuseFlow is staying off the internet."
		}
		return
	}
	if !asked && (st.NoUpdateCheck || !u.checked.IsZero() && time.Since(u.checked) < updateEvery) {
		return
	}
	u.checking, u.problem, u.result, u.checked = true, "", "", time.Now()
	source, client := u.source, u.client
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		found, err := source.Latest(ctx, client)
		a.update(func() {
			u.checking = false
			switch {
			case errors.Is(err, selfupdate.ErrNone):
				u.found, u.result = selfupdate.Release{}, "No newer version has been published."
			case err != nil:
				log.Printf("checking for a newer MuseFlow: %v", err)
				u.problem = capitalised(err.Error()) + "."
			case selfupdate.Newer(found.Version, u.current):
				u.found = found
				a.announceUpdate(asked)
			default:
				u.found, u.result = selfupdate.Release{}, "You have the newest version."
			}
		})
	})
}

// announceUpdate offers a version found: in a dialog once each time the app
// runs, and once in a notification when another program is in front.
func (a *App) announceUpdate(asked bool) {
	u := &a.upd
	version := u.found.Version
	if asked || u.offered == version {
		return
	}
	u.offered, u.show = version, true
	st := a.lib.Settings()
	if st.UpdateTold == version || a.desktop.notify == nil || a.desktop.focused == nil || a.desktop.focused() {
		return
	}
	st.UpdateTold = version
	a.lib.SetSettings(st)
	a.save()
	a.desktop.notify("MuseFlow "+version+" is out", "Open MuseFlow to update.", nil)
}

// installUpdate fetches the setup program of the version found and runs it.
// A copy the setup program did not install is shown where to get it instead.
func (a *App) installUpdate() {
	u := &a.upd
	if u.downloading || u.found.Version == "" {
		return
	}
	if !u.installed || u.found.URL == "" || u.launch == nil {
		a.openLink(u.found.Page)
		u.show = false
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	u.downloading, u.cancel, u.problem = true, cancel, ""
	u.done, u.total = 0, u.found.Size
	release, folder, client := u.found, u.folder, u.client
	a.spawn(func() {
		defer cancel()
		var shown time.Time
		path, err := selfupdate.Download(ctx, client, release, folder, func(done, _ int64) {
			if time.Since(shown) < 150*time.Millisecond {
				return
			}
			shown = time.Now()
			a.update(func() { u.done = done })
		})
		cancelled := errors.Is(ctx.Err(), context.Canceled)
		a.update(func() {
			u.downloading, u.cancel = false, nil
			if cancelled {
				return
			}
			if err == nil {
				err = u.launch(path)
			}
			if err != nil {
				log.Printf("updating MuseFlow: %v", err)
				u.problem = capitalised(err.Error()) + "."
			}
		})
	})
}

func (a *App) cancelUpdate() {
	if a.upd.cancel != nil {
		a.upd.cancel()
	}
}

// clearUpdates removes setup programs fetched before.
func (a *App) clearUpdates() {
	folder := a.upd.folder
	if folder == "" {
		return
	}
	a.run(func() {
		if err := os.RemoveAll(folder); err != nil {
			// The one that has just updated the app may still be closing.
			log.Print(err)
		}
	})
}

func megabytes(n int64) string { return fmt.Sprintf("%.0f MB", float64(n)/(1<<20)) }

// plainNotes is release notes without their Markdown marks.
func plainNotes(notes string) string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
		line = strings.TrimLeft(line, "#")
		line = strings.NewReplacer("**", "", "`", "").Replace(line)
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok {
			line = "•  " + rest
		}
		out = append(out, strings.TrimSpace(line))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// notesOf is the section of the changelog for a version, or the first one.
func notesOf(changelog, version string) string {
	var first, found []string
	var section string
	sections := 0
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		if name, ok := strings.CutPrefix(line, "## "); ok {
			section, sections = strings.TrimSpace(name), sections+1
			continue
		}
		if sections == 1 {
			first = append(first, line)
		}
		if section == version {
			found = append(found, line)
		}
	}
	if found == nil {
		found = first
	}
	return strings.TrimSpace(strings.Join(found, "\n"))
}

func notesBox(c *ui.Context, s theme.Scheme, notes string) {
	ui.Scroll(c.Key("notes")).MaxHeight(230).Radius(theme.RadiusLarge).Background(s.SurfaceLow).Children(func() {
		text(c, plainNotes(notes), 13, 500, s.OnSurfaceVariant).LineHeight(1.5).Padding(14, 16, 14, 16)
	})
}

// updateProgress is the bar of a download under way, with a way out.
func (a *App) updateProgress(c *ui.Context, s theme.Scheme) {
	u := &a.upd
	share := 0.0
	if u.total > 0 {
		share = float64(u.done) / float64(u.total)
	}
	ui.Progress(c, share).TextColor(s.Primary).Background(s.SurfaceHighest).Label("Downloading the update")
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		line(c, megabytes(u.done)+" of "+megabytes(u.total), 12.5, 600, s.OnSurfaceVariant).Grow(1)
		if button(c, "update-cancel", "Cancel", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.cancelUpdate()
		}
	})
}

// updateAction is what the main button offers for the version found.
func (a *App) updateAction() string {
	switch {
	case !a.upd.installed || a.upd.found.URL == "":
		return "Open on GitHub"
	case a.upd.problem != "":
		return "Try again"
	}
	return "Update now"
}

// updateDialog is shown when a newer version is found.
func (a *App) updateDialog(c *ui.Context, s theme.Scheme) {
	u := &a.upd
	panel := ui.Modal(c, &u.show, func() {
		ui.Column(c.Key("update")).Width(430).Gap(16).Padding(22).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(50, 50).Radius(25).Center().Background(s.PrimaryContainer).Shrink(0).Children(func() {
					ui.Icon(c, icons.ArrowCircleDown).FontSize(28).TextColor(s.OnPrimaryContainer)
				})
				ui.Column(c).Gap(2).AlignItems(ui.Start).Children(func() {
					line(c, "Update available", 19, 800, s.OnSurface)
					about := "Version " + u.found.Version
					if u.found.Size > 0 {
						about += " · " + megabytes(u.found.Size)
					}
					line(c, about, 13, 600, s.OnSurfaceVariant)
				})
			})
			if u.found.Notes != "" {
				notesBox(c, s, u.found.Notes)
			}
			if u.problem != "" {
				text(c, u.problem, 12.5, 600, rose)
			}
			if u.downloading {
				a.updateProgress(c, s)
				return
			}
			note := "MuseFlow closes, updates and opens again. Your music and settings stay."
			if !u.installed {
				note = "This copy was not set up by the installer, so get the new one from GitHub."
			}
			text(c, note, 12.5, 500, s.OnSurfaceVariant)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if button(c, "update-later", "Later", nil, ui.Transparent, s.OnSurface).Clicked() {
					u.show = false
				}
				if button(c, "update-now", a.updateAction(), nil, s.Primary, s.OnPrimary).Clicked() {
					a.installUpdate()
				}
			})
		})
	})
	dialog(panel, s)
}

// updatesCard is the updates' part of the settings.
func (a *App) updatesCard(c *ui.Context, s theme.Scheme) {
	u := &a.upd
	status := u.result
	switch {
	case u.current == "":
		status = "This build does not know its version, so it cannot check."
	case u.checking:
		status = "Checking for updates…"
	case u.found.Version != "":
		status = "Version " + u.found.Version + " is out."
	}
	if status != "" {
		text(c, status, 13, 600, s.OnSurface)
	}
	if u.problem != "" {
		text(c, u.problem, 12.5, 600, rose)
	}
	if u.downloading {
		a.updateProgress(c, s)
		return
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if u.current != "" && !u.checking && button(c, "update-check", "Check for updates", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.checkUpdate(true)
		}
		if u.found.Version != "" && button(c, "update-get", a.updateAction(), icons.ArrowCircleDown, s.Primary, s.OnPrimary).Clicked() {
			a.installUpdate()
		}
	})
}

// notesDialog shows what the running version changed.
func (a *App) notesDialog(c *ui.Context, s theme.Scheme) {
	panel := ui.Modal(c, &a.notesOpen, func() {
		ui.Column(c.Key("whats-new")).Width(430).Gap(14).Padding(22).Children(func() {
			title := "What’s new"
			if a.upd.current != "" {
				title += " in " + a.upd.current
			}
			line(c, title, 19, 800, s.OnSurface)
			notesBox(c, s, notesOf(assets.Changelog, a.upd.current))
			ui.Row(c).Justify(ui.End).Children(func() {
				if button(c, "notes-done", "Done", nil, s.Primary, s.OnPrimary).Clicked() {
					a.notesOpen = false
				}
			})
		})
	})
	dialog(panel, s)
}
