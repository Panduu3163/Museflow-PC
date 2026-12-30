package app

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/imports"
	"museflow/internal/theme"
)

func (a *App) openImport() {
	a.page, a.filter, a.pages = pageImport, nil, nil
	a.review.open = false
}

// chooseFile asks for a backup or data file and works out which it is.
func (a *App) chooseFile() {
	win := a.win
	a.run(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "Choose a backup or data file",
			Filters: []mygo.FileFilter{{Name: "Backups, Spotify data and playlists", Extensions: []string{"json", "zip", "csv", "m3u8", "m3u"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() { a.openFile(paths[0]) })
	})
}

// openFile takes a phone backup, a backup of this app or Spotify's data.
func (a *App) openFile(path string) {
	if a.scan != nil || a.imports.busy {
		a.say("Wait until the current work has finished")
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		a.importCSV(path)
		return
	case ".m3u", ".m3u8":
		a.importPlaylist(path)
		return
	}
	backup, err := imports.ReadPhoneBackup(path)
	switch {
	case err == nil:
		a.restorePhone(backup)
	case !errors.Is(err, imports.ErrNotPhoneBackup):
		a.say(err.Error())
	case isLibraryBackup(path):
		a.ask("Replace your library?", "This is a backup from MuseFlow PC. Likes, playlists, history and settings become those in it. Your music files are not touched.",
			"Restore", "", false, func(string) { a.restoreBackup(path) })
	default:
		a.importSpotifyFile(path)
	}
}

func (a *App) importView(c *ui.Context, s theme.Scheme) {
	if a.review.open {
		a.reviewView(c, s)
		return
	}
	a.pageTitle(c, s, "Bring your music", nil)
	m := &a.imports
	ui.Scroll(c.Key("import")).TrackScroll(a.scrollFor(pageImport)).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Gap(14).Padding(2, pagePad, a.clearance(), pagePad).MaxWidth(820).Children(func() {
			card := func(title string, icon *ui.SVG, body func()) {
				ui.Column(c.Key("card-" + title)).Gap(12).Padding(20).Radius(theme.RadiusXL).Background(s.SurfaceLow).Children(func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(38, 38).Radius(theme.RadiusFull).Center().Background(s.PrimaryContainer).Children(func() {
							ui.Icon(c, icon).FontSize(19).TextColor(s.OnPrimaryContainer)
						})
						line(c, title, 17, 800, s.OnSurface)
					})
					body()
				})
			}
			say := func(message string) { text(c, message, 13.5, 500, s.OnSurfaceVariant) }
			a.importProgress(c, s)

			if n := len(a.review.waiting()); n > 0 {
				card("Songs to check", icons.CheckCircleFill, func() {
					say(count(n, "song was", "songs were") + " not certain enough to add. Listen to what was found and choose.")
					ui.Row(c).Children(func() {
						if button(c, "import-review", "Check them", icons.CheckCircleFill, s.Primary, s.OnPrimary).Clicked() {
							a.openReview()
						}
					})
				})
			}
			if !a.web() {
				say("Turn online music on in Settings to fetch from YouTube Music or Spotify.")
			}
			card("YouTube Music", icons.VinylRecord, func() {
				if !a.account.signed {
					say("Sign in to fetch your liked songs, playlists, followed artists, albums and history, and to get your own recommendations.")
					ui.Row(c).Children(func() {
						if button(c, "import-sign-in", "Sign in", icons.UserCircle, s.Primary, s.OnPrimary).Clicked() {
							a.navigate(pageSettings)
						}
					})
					return
				}
				say("Your liked songs, playlists, followed artists, albums and recently heard songs. It happens after signing in and once a day.")
				if at := a.lib.Settings().SyncedYTM; !at.IsZero() {
					say("Last fetched " + at.Format("2 January, 15:04"))
				}
				ui.Row(c).Children(func() {
					if button(c, "sync-ytm", "Fetch now", icons.ArrowClockwise, s.Primary, s.OnPrimary).Clicked() {
						a.syncYTM(false)
					}
				})
			})

			card("A link", icons.Plus, func() {
				say("A MuseFlow share code, or a public playlist or album from YouTube Music, YouTube or Spotify. Spotify shows other apps only the first 100 songs of a list: for all of them, select the songs in Spotify, copy, and paste them here.")
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					box := ui.Row(c).Grow(1).MinWidth(0).Height(42).Padding(0, 14, 0, 14).AlignItems(ui.Center).
						Radius(theme.RadiusMedium).Background(s.SurfaceHighest)
					box.Children(func() {
						field := ui.TextInputBase(c.Key("link"), &m.link).Grow(1).MinWidth(0).FontSize(14).
							TextColor(s.OnSurface).Label("Link").Placeholder("Paste a link or a share code")
						if field.Submitted() {
							a.importLink()
						}
					})
					if button(c, "import-link", "Import", nil, s.Primary, s.OnPrimary).Clicked() {
						a.importLink()
					}
				})
			})

			card("A file", icons.Download, func() {
				say("A backup from the MuseFlow phone app: liked songs, playlists, artists, albums and history come over; the phone's settings do not.")
				say("Spotify's data download (the zip, from your Spotify account's privacy page), a playlist saved as .csv or .m3u8, or a MuseFlow PC backup, work too.")
				ui.Row(c).Children(func() {
					if button(c, "import-file", "Choose a file", icons.FolderOpen, s.Primary, s.OnPrimary).Clicked() {
						a.chooseFile()
					}
				})
			})
		})
	})
}

// importProgress shows what is being fetched, or how the last fetch ended.
func (a *App) importProgress(c *ui.Context, s theme.Scheme) {
	m := &a.imports
	if !m.busy && m.result == "" && m.problem == "" {
		return
	}
	ui.Column(c.Key("progress")).Gap(10).Padding(18).Radius(theme.RadiusXL).Background(s.SurfaceHigh).Children(func() {
		switch {
		case m.busy:
			label := m.label
			if m.total > 0 {
				label += " · " + itoa(m.done) + " of " + itoa(m.total)
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				a.loader(c, s, "loader", 30)
				line(c, label, 14, 700, s.OnSurface).Grow(1)
				if button(c, "stop-import", "Stop", nil, ui.Transparent, s.OnSurface).Clicked() {
					a.stopImport()
				}
			})
			share := float32(0)
			if m.total > 0 {
				share = float32(m.done) / float32(m.total)
			}
			ui.Box(c).Height(6).Radius(3).Background(s.OnSurface.Alpha(0.14)).Label("Progress").Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, s.Primary, 3)
			})
		case m.problem != "":
			text(c, m.problem, 14, 600, rose)
		default:
			text(c, m.result, 14, 800, s.OnSurface)
			if m.note != "" {
				text(c, m.note, 12.5, 500, s.OnSurfaceVariant)
			}
		}
	})
}
