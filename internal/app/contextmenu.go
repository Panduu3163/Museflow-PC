package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Each thing that can be right-clicked has a menu of its own, headed by what it
// is for, so that it is plain which song or list the choices act on.

const menuWide = 244

// menuHead is the top of a menu: the picture and names of what it is for. It
// cannot be chosen.
func (a *App) menuHead(c *ui.Context, m *ui.Menu, t library.Track, title, detail string, round bool) {
	s, _ := a.themeFor(c.Theme().Dark)
	item := m.Item(title)
	item.Disabled(true)
	item.Content(func(content ui.MenuItemContent) {
		c := content.Context
		radius := float32(theme.RadiusSmall)
		if round {
			radius = 21
		}
		ui.Row(c).Width(menuWide).Gap(11).AlignItems(ui.Center).Padding(1, 0, 1, 0).Children(func() {
			a.cover(c, t, 42, 42, radius, 128)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
				line(c, title, 13.5, 800, s.OnSurface).MaxWidth(menuWide - 56)
				if detail != "" {
					line(c, detail, 12, 500, s.OnSurfaceVariant).MaxWidth(menuWide - 56)
				}
			})
		})
	})
	m.Separator()
}

// menuRemove is an item that deletes something, in the colour that says so.
func menuRemove(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	item := m.Item(label)
	item.Danger()
	item.Content(func(content ui.MenuItemContent) {
		c := content.Context
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(17).TextColor(rose)
			line(c, label, 13.5, 600, rose)
		})
	})
	return item
}

// playChoices are how any list of songs can be played.
func (a *App) playChoices(m *ui.Menu, ids []int) {
	none := len(ids) == 0
	if menuEntry(m, icons.PlayFill, "Play").Disabled(none).Chosen() {
		a.playList(ids, 0)
	}
	if menuEntry(m, icons.Shuffle, "Shuffle play").Disabled(none).Chosen() {
		a.playList(a.shuffled(ids), 0)
	}
	if menuEntry(m, iconPlayNext, "Play next").Disabled(none).Chosen() {
		// From the last, so that they come in their own order.
		for _, id := range slices.Backward(ids) {
			a.playNext(id)
		}
	}
	if menuEntry(m, icons.Queue, "Add to queue").Disabled(none).Chosen() {
		for _, id := range ids {
			a.enqueue(id)
		}
	}
}

// addToPlaylists offers to put songs in a playlist of one's own.
func (a *App) addToPlaylists(m *ui.Menu, ids []int, skip int) {
	submenu(m, icons.ListPlus, "Add to playlist", func(sub *ui.Menu) {
		for _, g := range a.lists.playlists {
			if g.id == skip {
				continue
			}
			if sub.Item(g.name).Chosen() {
				kept := make([]int, len(ids))
				for i, id := range ids {
					kept[i] = a.keep(id)
				}
				if a.lib.AddToPlaylist(g.id, kept...) == 0 {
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
			a.newPlaylist(ids)
		}
	})
}

func (a *App) downloadChoice(m *ui.Menu, ids []int) {
	if menuEntry(m, icons.Download, "Download all").Disabled(!a.web() || len(a.wantsDownload(ids)) == 0).Chosen() {
		a.downloadAll(ids)
	}
}

// groupMenu is the menu of a playlist, an artist or an album of the library.
func (a *App) groupMenu(c *ui.Context, g group, round bool) func(*ui.Menu) {
	switch {
	case g.id != 0:
		return a.playlistCardMenu(c, g)
	case round:
		return a.artistMenu(c, g, "")
	}
	return a.albumMenu(c, g)
}

func (a *App) playlistCardMenu(c *ui.Context, g group) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.menuHead(c, m, a.cover1(g), g.name, "Playlist · "+songs(len(g.ids)), false)
		a.playChoices(m, g.ids)
		m.Separator()
		if menuEntry(m, icons.ListBullets, "Open").Chosen() {
			a.openPlaylist(g.id)
		}
		if menuEntry(m, iconShare, "Share…").Disabled(len(g.ids) == 0).Chosen() {
			a.shareGroup(g, "Playlist")
		}
		a.addToPlaylists(m, g.ids, g.id)
		a.downloadChoice(m, g.ids)
		if menuEntry(m, iconEdit, "Rename").Chosen() {
			a.ask("Rename playlist", "", "Rename", g.name, true, func(name string) {
				a.lib.RenamePlaylist(g.id, name)
				a.changed()
			})
		}
		if menuEntry(m, icons.FolderOpen, "Export as a file").Disabled(len(g.ids) == 0).Chosen() {
			a.exportPlaylist(g)
		}
		m.Separator()
		if menuRemove(m, icons.Trash, "Delete playlist").Chosen() {
			a.ask("Delete “"+g.name+"”?", "The songs stay in your library.", "Delete", "", false, func(string) {
				a.lib.DeletePlaylist(g.id)
				if a.filter != nil && a.filter.id == g.id {
					a.filter, a.tab = nil, tabPlaylists
				}
				a.changed()
			})
		}
	}
}

func (a *App) albumMenu(c *ui.Context, g group) func(*ui.Menu) {
	return func(m *ui.Menu) {
		detail := songs(len(g.ids))
		if g.detail != "" {
			detail = g.detail + " · " + detail
		}
		a.menuHead(c, m, a.cover1(g), g.name, detail, false)
		a.playChoices(m, g.ids)
		m.Separator()
		if menuEntry(m, icons.VinylRecord, "Open album").Chosen() {
			a.open("Album", g)
		}
		if len(g.ids) > 0 {
			if t, ok := a.track(g.ids[0]); ok && menuEntry(m, icons.UserCircle, "Go to artist").Disabled(t.Artist == "").Chosen() {
				a.goToArtist(t)
			}
		}
		a.addToPlaylists(m, g.ids, 0)
		a.downloadChoice(m, g.ids)
		if menuEntry(m, iconShare, "Share…").Disabled(len(g.ids) == 0).Chosen() {
			a.shareGroup(g, "Album")
		}
	}
}

// artistMenu is for an artist's card. page is their address online, when the
// card knows it.
func (a *App) artistMenu(c *ui.Context, g group, page string) func(*ui.Menu) {
	return func(m *ui.Menu) {
		t := a.cover1(g)
		for _, f := range a.lists.followed {
			if sameName(f.Name, g.name) && f.Image != "" {
				t = library.Track{Video: f.ID, Art: f.Image, Title: g.name}
				break
			}
		}
		a.menuHead(c, m, t, g.name, "Artist · "+songs(len(g.ids))+" of yours", true)
		a.playChoices(m, g.ids)
		m.Separator()
		if menuEntry(m, icons.MusicNotes, "Your songs by them").Chosen() {
			a.open("Artist", g)
		}
		if a.web() && menuEntry(m, icons.UserCircle, "Artist page on YouTube Music").Chosen() {
			switch {
			case page != "":
				a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: page, Title: g.name})
			default:
				a.findArtist(g.name)
			}
		}
		a.addToPlaylists(m, g.ids, 0)
		a.downloadChoice(m, g.ids)
		if menuEntry(m, iconShare, "Share…").Disabled(len(g.ids) == 0).Chosen() {
			a.shareGroup(g, "Artist")
		}
	}
}

// mixMenu is for a mix MuseFlow made, which is kept only by saving it.
func (a *App) mixMenu(c *ui.Context, g group) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.menuHead(c, m, a.cover1(g), g.name, "Mix · "+songs(len(g.ids)), false)
		a.playChoices(m, g.ids)
		m.Separator()
		if menuEntry(m, icons.Plus, "Save as a playlist").Chosen() {
			kept := make([]int, len(g.ids))
			for i, id := range g.ids {
				kept[i] = a.keep(id)
			}
			if a.lib.ImportPlaylist(g.name, "", kept) != 0 {
				a.changed()
				a.say("Saved to your playlists")
			}
		}
		if menuEntry(m, iconShare, "Share…").Chosen() {
			a.shareGroup(g, "Mix")
		}
		a.downloadChoice(m, g.ids)
	}
}

// withPage reads an online album, artist or playlist and hands it to do.
func (a *App) withPage(item ytm.Item, do func(page ytm.Page)) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	a.say("Opening “" + item.Title + "”…")
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		page, err := a.readPage(ctx, item)
		a.update(func() {
			if err != nil {
				a.say(err.Error())
				return
			}
			a.message = ""
			do(page)
		})
	})
}

// onlineLink is the address of an online album, artist or playlist.
func onlineLink(item ytm.Item) string {
	switch item.Kind {
	case ytm.Playlist:
		return youtubeList + strings.TrimPrefix(item.BrowseID, "VL")
	case ytm.Album:
		return "https://music.youtube.com/browse/" + item.BrowseID
	case ytm.Artist:
		return "https://music.youtube.com/channel/" + item.BrowseID
	}
	return ""
}

// onlineMenu is for a card or row of something on YouTube Music that is not a
// song.
func (a *App) onlineMenu(c *ui.Context, item ytm.Item) func(*ui.Menu) {
	return func(m *ui.Menu) {
		detail := item.Subtitle
		if detail == "" {
			detail = item.Artist
		}
		a.menuHead(c, m, cardArt(item), item.Title, detail, item.Kind == ytm.Artist)
		if menuEntry(m, icons.PlayFill, "Play").Chosen() {
			a.playItem(item)
		}
		if menuEntry(m, icons.Shuffle, "Shuffle play").Chosen() {
			a.withPage(item, func(page ytm.Page) { a.playList(a.shuffled(a.songIDs(page.Songs())), 0) })
		}
		if menuEntry(m, icons.ListBullets, "Open").Chosen() {
			a.openOnline(item)
		}
		m.Separator()
		switch item.Kind {
		case ytm.Playlist:
			if menuEntry(m, icons.Plus, "Save to your playlists").Chosen() {
				a.withPage(item, func(page ytm.Page) {
					name := page.Title
					if name == "" {
						name = item.Title
					}
					if a.lib.ImportPlaylist(name, "ytm:VL"+strings.TrimPrefix(item.BrowseID, "VL"), a.addSongs(page.Songs())) != 0 {
						a.changed()
						a.say("Saved to your playlists")
					}
				})
			}
		case ytm.Album:
			saved := slices.ContainsFunc(a.lists.savedAlbums, func(x library.Album) bool { return x.ID == item.BrowseID })
			label, icon := "Save album", icons.Plus
			if saved {
				label, icon = "Remove from saved", icons.HeartFill
			}
			if menuEntry(m, icon, label).Chosen() {
				if saved {
					a.lib.RemoveAlbum(item.BrowseID)
				} else {
					a.lib.SaveAlbums(library.Album{ID: item.BrowseID, Title: item.Title, Artist: item.Artist, Image: item.Thumbnail})
				}
				a.changed()
			}
		case ytm.Artist:
			following := slices.ContainsFunc(a.lists.followed, func(x library.Artist) bool { return x.ID == library.ArtistPage(item.BrowseID) })
			label, icon := "Follow", icons.Plus
			if following {
				label, icon = "Unfollow", icons.HeartFill
			}
			if menuEntry(m, icon, label).Chosen() {
				if following {
					a.lib.Unfollow(item.BrowseID)
				} else {
					a.lib.Follow(library.Artist{ID: item.BrowseID, Name: item.Title, Image: item.Thumbnail})
				}
				a.changed()
			}
		}
		if menuEntry(m, iconShare, "Copy link").Chosen() {
			a.copyText(onlineLink(item), "Link")
		}
	}
}

// headedSongMenu is a song's menu where the song is not being queued: the
// player and the queue.
func (a *App) headedSongMenu(c *ui.Context, t library.Track) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.menuHead(c, m, t, t.Title, t.Artist, false)
		a.songActions(m, t)
	}
}

// cardSongMenu is the whole menu of a song on a card or in a list.
func (a *App) cardSongMenu(c *ui.Context, t library.Track) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.menuHead(c, m, t, t.Title, t.Artist, false)
		a.songMenu(m, t)
	}
}
