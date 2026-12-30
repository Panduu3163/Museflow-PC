package app

import (
	"encoding/json"
	"io"
	"os"
	"slices"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

func followedItem(a library.Artist) ytm.Item {
	return ytm.Item{Kind: ytm.Artist, BrowseID: a.ID, Title: a.Name, Subtitle: "Artist", Thumbnail: a.Image}
}

func savedItem(a library.Album) ytm.Item {
	return ytm.Item{Kind: ytm.Album, BrowseID: a.ID, Title: a.Title, Subtitle: a.Artist, Thumbnail: a.Image}
}

// collection is what the listener follows and has saved, as cards.
func (a *App) collection() (artists, albums []ytm.Item) {
	for _, ar := range a.lists.followed {
		artists = append(artists, followedItem(ar))
	}
	for _, al := range a.lists.savedAlbums {
		albums = append(albums, savedItem(al))
	}
	return artists, albums
}

func (a *App) followingTab(c *ui.Context, s theme.Scheme) {
	artists, albums := a.collection()
	width, _ := c.Size()
	const cardSize, gap = 172, 18
	columns := max(2, int((width-railWidth-8-2*pagePad+gap)/(cardSize+gap)))
	var lines []entry
	var height float32
	grid := func(title string, items []ytm.Item) {
		if len(items) == 0 {
			return
		}
		height += a.inLibrary.barHeight()
		lines = append(lines, entry{title, func() { heading(c, s, title) }})
		for start := 0; start < len(items); start += columns {
			row := items[start:min(start+columns, len(items))]
			height += a.inLibrary.cardHeight()
			lines = append(lines, entry{title + itoa(start), func() {
				ui.Row(c).Gap(gap).Padding(8, pagePad, 10, pagePad).AlignItems(ui.Start).Children(func() {
					for _, item := range row {
						a.itemCard(c, s, "following", item)
					}
				})
			}})
		}
	}
	grid("Artists you follow", artists)
	grid("Saved albums", albums)
	if len(artists)+len(albums) == 0 {
		lines = append(lines, entry{"none", func() {
			note(c, s, "Follow an artist or save an album from its page, or connect an account under Import.")
		}})
	}
	a.libraryLines(c, s, height, lines)
}

// followButton follows the artist or saves the album of an open page.
func (a *App) followButton(c *ui.Context, s theme.Scheme, item ytm.Item, page ytm.Page) {
	switch item.Kind {
	case ytm.Artist:
		following := slices.ContainsFunc(a.lists.followed, func(x library.Artist) bool { return x.ID == library.ArtistPage(item.BrowseID) })
		label, icon := "Follow", icons.Plus
		if following {
			label, icon = "Following", icons.HeartFill
		}
		if button(c, "web-follow", label, icon, s.SurfaceHighest, s.OnSurface).Clicked() {
			if following {
				a.lib.Unfollow(item.BrowseID)
			} else {
				a.lib.Follow(library.Artist{ID: item.BrowseID, Name: page.Title, Image: page.Thumbnail})
			}
			a.changed()
		}
	case ytm.Album:
		saved := slices.ContainsFunc(a.lists.savedAlbums, func(x library.Album) bool { return x.ID == item.BrowseID })
		label, icon := "Save", icons.Plus
		if saved {
			label, icon = "Saved", icons.HeartFill
		}
		if button(c, "web-save", label, icon, s.SurfaceHighest, s.OnSurface).Clicked() {
			if saved {
				a.lib.RemoveAlbum(item.BrowseID)
			} else {
				artist := item.Artist
				if artist == "" && len(page.Songs()) > 0 {
					artist = page.Songs()[0].Artist
				}
				a.lib.SaveAlbums(library.Album{ID: item.BrowseID, Title: page.Title, Artist: artist, Image: page.Thumbnail})
			}
			a.changed()
		}
	}
}

// collectionShelves are the home page's rows of what was followed and saved.
// The order changes daily, so that it is not the same few names each time.
func (a *App) collectionShelves(c *ui.Context, s theme.Scheme) {
	if !a.web() {
		return
	}
	artists, albums := a.collection()
	shuffled := func(items []ytm.Item, salt int) []ytm.Item {
		order := make([]int, len(items))
		for i := range order {
			order[i] = i
		}
		out := make([]ytm.Item, 0, len(items))
		for _, i := range daily(order, a.home_.day, salt) {
			out = append(out, items[i])
		}
		return out
	}
	if len(artists) > 0 {
		a.webShelf(c, s, "followed", ytm.Section{Title: "Artists you follow", Items: shuffled(artists, 4)})
	}
	if len(albums) > 0 {
		a.webShelf(c, s, "saved", ytm.Section{Title: "Saved albums", Items: shuffled(albums, 5)})
	}
}

// isLibraryBackup says whether the file is a backup of this app.
func isLibraryBackup(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var shape struct {
		Version int `json:"version"`
		NextID  int `json:"nextId"`
	}
	return json.NewDecoder(io.LimitReader(f, 256<<20)).Decode(&shape) == nil && shape.Version == 1 && shape.NextID > 0
}
