package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// prompt is the one small dialog: a question with a name to type, or a yes.
type prompt struct {
	open               bool
	title, note, value string
	action             string
	input, focused     bool
	done               func(value string)
}

func (a *App) dialogOpen() bool {
	return a.prompt.open || a.soundOpen || a.phone.open || a.details.open ||
		a.intro.open || a.notesOpen || a.upd.show || a.adding.open || a.sharing.open
}

// ask opens the dialog; done runs when it is confirmed.
func (a *App) ask(title, note, action, value string, input bool, done func(string)) {
	a.prompt = prompt{open: true, title: title, note: note, action: action, value: value, input: input, done: done}
}

func (a *App) dialogs(c *ui.Context, s theme.Scheme) {
	if a.soundOpen {
		a.soundDialog(c, s)
	}
	if a.phone.open {
		a.phoneDialog(c, s)
	}
	if a.details.open {
		a.detailsDialog(c, s)
	}
	if a.adding.open {
		a.addDialog(c, s)
	}
	if a.sharing.open {
		a.shareDialog(c, s)
	}
	if a.notesOpen {
		a.notesDialog(c, s)
	}
	// A download under way is not dismissed by a click beside its dialog.
	if a.upd.downloading {
		a.upd.show = true
	}
	// An offer waits for the welcome to be over.
	if a.upd.show && !a.intro.open {
		a.updateDialog(c, s)
	}
	if !a.prompt.open {
		return
	}
	panel := ui.Modal(c, &a.prompt.open, func() {
		p := &a.prompt
		ui.Column(c.Key("prompt")).Width(380).Gap(14).Padding(22).Children(func() {
			line(c, p.title, 19, 800, s.OnSurface)
			if p.note != "" {
				text(c, p.note, 13.5, 500, s.OnSurfaceVariant)
			}
			submit := false
			if p.input {
				box := ui.Row(c).Height(46).Padding(0, 16, 0, 16).AlignItems(ui.Center).Radius(theme.RadiusMedium).Background(s.SurfaceHighest)
				box.Children(func() {
					field := ui.TextInputBase(c.Key("prompt-field"), &p.value).Grow(1).FontSize(15).TextColor(s.OnSurface).Label("Name")
					if !p.focused {
						field.Focus()
						p.focused = true
					}
					submit = field.Submitted()
				})
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if button(c, "prompt-cancel", "Cancel", nil, ui.Transparent, s.OnSurface).Clicked() {
					p.open = false
				}
				if button(c, "prompt-done", p.action, nil, s.Primary, s.OnPrimary).Clicked() {
					submit = true
				}
			})
			if submit && (!p.input || strings.TrimSpace(p.value) != "") {
				p.open = false
				p.done(strings.TrimSpace(p.value))
			}
		})
	})
	dialog(panel, s)
}

func (a *App) changed() {
	a.refresh()
	a.save()
}

// newPlaylist asks for a name, then makes a playlist holding tracks.
func (a *App) newPlaylist(tracks []int) {
	tracks = slices.Clone(tracks)
	a.ask("New playlist", "", "Create", "", true, func(name string) {
		for i := range tracks {
			tracks[i] = a.keep(tracks[i])
		}
		id := a.lib.CreatePlaylist(name)
		a.lib.AddToPlaylist(id, tracks...)
		a.changed()
		if len(tracks) == 0 {
			a.openPlaylist(id)
		} else {
			a.say("Added to " + name)
		}
	})
}

func (a *App) openPlaylist(id int) {
	i := slices.IndexFunc(a.lists.playlists, func(g group) bool { return g.id == id })
	if i >= 0 {
		a.tab = tabPlaylists
		a.open("Playlist", a.lists.playlists[i])
	}
}

// playlistMenu adds the playlist items to a song's menu.
func (a *App) playlistMenu(m *ui.Menu, t library.Track) {
	submenu(m, icons.ListPlus, "Add to playlist", func(sub *ui.Menu) {
		for _, g := range a.lists.playlists {
			if sub.Item(g.name).Chosen() {
				if a.lib.AddToPlaylist(g.id, a.keep(t.ID)) == 0 {
					a.say("Already on " + g.name)
				} else {
					a.changed()
					a.say("Added to " + g.name)
				}
			}
		}
		if len(a.lists.playlists) > 0 {
			sub.Separator()
		}
		if sub.Item("New playlist…").Chosen() {
			a.newPlaylist([]int{t.ID})
		}
	})
	// Not over the full player, where "Move up" is the queue's.
	if a.filter == nil || a.kind != "Playlist" || a.page != pageLibrary || a.now.open {
		return
	}
	id := a.filter.id
	at := slices.Index(a.filter.ids, t.ID)
	if at < 0 {
		return
	}
	move := func(by int) {
		// Step past songs that are not shown, so one press moves one row.
		other := a.filter.ids[at+by]
		all := a.lib.Playlists()
		i := slices.IndexFunc(all, func(p library.Playlist) bool { return p.ID == id })
		if i < 0 {
			return
		}
		a.lib.MoveInPlaylist(id, t.ID, slices.Index(all[i].Tracks, other)-slices.Index(all[i].Tracks, t.ID))
		a.changed()
	}
	if menuEntry(m, iconUp, "Move up").Disabled(at == 0).Chosen() {
		move(-1)
	}
	if menuEntry(m, iconDown, "Move down").Disabled(at == len(a.filter.ids)-1).Chosen() {
		move(1)
	}
	if menuEntry(m, icons.Trash, "Remove from this playlist").Chosen() {
		a.lib.RemoveFromPlaylist(id, t.ID)
		a.changed()
	}
}

// playlistActions are the buttons beside Play on a playlist's header.
func (a *App) playlistActions(c *ui.Context, s theme.Scheme, g group) {
	if button(c, "rename-playlist", "Rename", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
		a.ask("Rename playlist", "", "Rename", g.name, true, func(name string) {
			a.lib.RenamePlaylist(g.id, name)
			a.changed()
		})
	}
	if button(c, "share-playlist", "Share", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
		a.shareGroup(g, "Playlist")
	}
	if iconButton(c, "export-playlist", "Export as .m3u8", icons.Download, 40, s.OnSurface, s.SurfaceHighest).Clicked() {
		a.exportPlaylist(g)
	}
	if iconButton(c, "delete-playlist", "Delete playlist", icons.Trash, 40, s.OnSurface, s.SurfaceHighest).Clicked() {
		a.ask("Delete “"+g.name+"”?", "The songs stay in your library.", "Delete", "", false, func(string) {
			a.lib.DeletePlaylist(g.id)
			a.filter, a.tab = nil, tabPlaylists
			a.changed()
		})
	}
}

// fileName makes a playlist name safe to suggest as a file name.
func fileName(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
}

func (a *App) exportPlaylist(g group) {
	win := a.win
	a.run(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "Export playlist",
			DefaultPath: fileName(g.name) + ".m3u8", Filters: []mygo.FileFilter{{Name: "Playlists", Extensions: []string{"m3u8"}}}})
		if err != nil || path == "" {
			return
		}
		if filepath.Ext(path) == "" {
			path += ".m3u8"
		}
		err = a.lib.ExportM3U(g.id, path)
		a.update(func() {
			if err != nil {
				a.say("Could not export: " + err.Error())
			} else {
				a.say("Exported " + g.name)
			}
		})
	})
}

func (a *App) importPlaylist(path string) {
	id, found, missing, err := a.lib.ImportM3U(path)
	if err != nil {
		a.say("Could not import: " + err.Error())
		return
	}
	a.changed()
	a.openPlaylist(id)
	message := "Imported " + songs(found)
	if missing > 0 {
		message += ", " + itoa(missing) + " not in your library"
	}
	a.say(message)
}
