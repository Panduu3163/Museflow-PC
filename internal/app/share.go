package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/imports"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Playlists are shared as a link, when they live on YouTube Music, or as a
// share code that holds the songs, which the phone app reads too. What someone
// sends is pasted into one box.

type addingState struct {
	open    bool
	text    string
	focused bool
}

type sharingState struct {
	open       bool
	name       string
	code, link string
	songs      int
	left       int // files on this PC, which cannot travel
}

const youtubeList = "https://music.youtube.com/playlist?list="

// shareGroup offers the ways a playlist, album, artist or mix of the library
// can be sent: its address on YouTube Music when it has one, and a share code.
func (a *App) shareGroup(g group, kind string) {
	var link string
	switch kind {
	case "Playlist":
		for _, p := range a.lib.Playlists() {
			if p.ID == g.id {
				if id, ok := strings.CutPrefix(p.Source, "ytm:VL"); ok {
					link = youtubeList + id
				}
			}
		}
	case "Album", "Artist":
		for _, id := range g.ids {
			t, ok := a.track(id)
			if !ok {
				continue
			}
			if kind == "Album" && t.AlbumID != "" {
				link = onlineLink(ytm.Item{Kind: ytm.Album, BrowseID: t.AlbumID})
				break
			}
			if kind == "Artist" && t.ArtistID != "" && sameName(t.Artist, g.name) {
				link = onlineLink(ytm.Item{Kind: ytm.Artist, BrowseID: t.ArtistID})
				break
			}
		}
	}
	var songs []imports.SharedSong
	left := 0
	for _, id := range g.ids {
		t, ok := a.track(id)
		if !ok {
			continue
		}
		if t.Video == "" {
			left++
			continue
		}
		songs = append(songs, imports.SharedSong{Title: t.Title, Artist: t.Artist, Album: t.Album, Image: t.Art,
			VideoID: t.Video, Seconds: t.Seconds, ArtistID: t.ArtistID, AlbumID: t.AlbumID})
	}
	code, err := imports.EncodeShare(g.name, songs)
	if err != nil {
		if link == "" {
			a.say(capitalised(err.Error()))
			return
		}
		code = ""
	}
	a.sharing = sharingState{open: true, name: g.name, code: code, link: link, songs: len(songs), left: left}
}

// message is what is copied for a share code, saying what to do with it.
func (s sharingState) message() string {
	return "\"" + s.name + "\" - a MuseFlow playlist (" + count(s.songs, "song", "songs") + ")\n\n" +
		"To add it in MuseFlow, open your library, choose Add music, then From a link, share code or file (on a phone: Import shared playlist), and paste this:\n" + s.code
}

func (a *App) shareDialog(c *ui.Context, s theme.Scheme) {
	sh := &a.sharing
	copied := func(text, told string) {
		c.WriteClipboard(text)
		sh.open = false
		a.say(told)
	}
	panel := ui.Modal(c, &sh.open, func() {
		ui.Column(c.Key("share")).Width(430).Gap(12).Padding(22).Children(func() {
			line(c, "Share “"+sh.name+"”", 19, 800, s.OnSurface)
			if sh.link != "" {
				if choiceRow(c, s, "share-link", icons.ArrowSquareOut, "Copy the YouTube Music link",
					"Opens anywhere. A playlist must be public or unlisted there.", nil, s.OnSurfaceVariant) {
					copied(sh.link, "Link copied")
				}
			}
			if sh.code != "" {
				note := count(sh.songs, "song", "songs") + " as text to paste into a message. It opens in MuseFlow on a PC or a phone."
				if sh.left > 0 {
					note += " " + count(sh.left, "file", "files") + " on this PC cannot go with it."
				}
				if choiceRow(c, s, "share-code", icons.ArrowSquareOut, "Copy a share code", note, nil, s.OnSurfaceVariant) {
					copied(sh.message(), "Share code copied")
				}
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				if button(c, "share-close", "Close", nil, ui.Transparent, s.OnSurface).Clicked() {
					sh.open = false
				}
			})
		})
	})
	dialog(panel, s)
}

func (a *App) openAdding() { a.adding = addingState{open: true} }

// add takes what is in the box.
func (a *App) add() {
	text := strings.TrimSpace(a.adding.text)
	if text == "" {
		a.say("Paste a share code or a link first")
		return
	}
	a.adding.open = false
	a.imports.link = text
	a.importLink()
}

func (a *App) addDialog(c *ui.Context, s theme.Scheme) {
	d := &a.adding
	panel := ui.Modal(c, &d.open, func() {
		ui.Column(c.Key("add-playlist")).Width(500).Gap(12).Padding(22).Children(func() {
			line(c, "Add a playlist", 19, 800, s.OnSurface)
			text(c, "Paste what you were sent: a MuseFlow share code, or a link from YouTube Music, YouTube or Spotify. Several Spotify song links can be pasted together.",
				13, 500, s.OnSurfaceVariant).LineHeight(1.4)
			box := ui.Column(c).Height(120).Padding(10, 14, 10, 14).Radius(theme.RadiusMedium).Background(s.SurfaceHighest)
			box.Children(func() {
				field := ui.TextAreaBase(c.Key("add-text"), &d.text).Grow(1).FontSize(13.5).TextColor(s.OnSurface).
					Label("Share code or link").Placeholder("Paste here")
				if !d.focused {
					field.Focus()
					d.focused = true
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if button(c, "add-paste", "Paste", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
					d.text = c.ReadClipboard()
				}
				if button(c, "add-file", "From a file…", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
					d.open = false
					a.chooseFile()
				}
				ui.Box(c).Grow(1)
				if button(c, "add-cancel", "Cancel", nil, ui.Transparent, s.OnSurface).Clicked() {
					d.open = false
				}
				if button(c, "add-go", "Add", nil, s.Primary, s.OnPrimary).Clicked() {
					a.add()
				}
			})
		})
	})
	dialog(panel, s)
}

// addShared makes a playlist of a share code.
func (a *App) addShared(text string) {
	name, songs, err := imports.DecodeShare(text)
	if err != nil {
		a.say(capitalised(err.Error()))
		return
	}
	items := make([]ytm.Item, len(songs))
	for i, s := range songs {
		items[i] = ytm.Item{Kind: ytm.Song, VideoID: s.VideoID, Title: s.Title, Artist: s.Artist, Album: s.Album,
			Seconds: s.Seconds, Thumbnail: s.Image, ArtistID: s.ArtistID, AlbumID: s.AlbumID}
	}
	// The same code added again renews its playlist rather than making two.
	_, payload, _ := strings.Cut(text, "museflow-playlist:")
	sum := sha256.Sum256([]byte(strings.TrimSpace(payload)))
	id := a.lib.ImportPlaylist(name, "share:"+hex.EncodeToString(sum[:8]), a.addSongs(items))
	if id == 0 {
		a.say("That playlist could not be added")
		return
	}
	a.imports.link = ""
	a.changed()
	a.openPlaylist(id)
	a.say("Added “" + name + "”, " + count(len(songs), "song", "songs"))
}

// Beyond this many links, a paste is cut short.
const trackLinks = 500

// importTracks makes a playlist of Spotify song links, reading each from the
// page Spotify offers to other sites. This has no limit of 100, as a list's
// page has.
func (a *App) importTracks(ids []string) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	embed, client := a.imports.embed, a.imports.client
	if embed == "" {
		embed = imports.SpotifyEmbed
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	note := ""
	if len(ids) > trackLinks {
		ids, note = ids[:trackLinks], "Only the first 500 links were read."
	}
	a.fetchInto("Reading the Spotify songs", false, func(ctx context.Context, report progress) (func() string, error) {
		list := imports.List{Name: "Songs from Spotify"}
		unread := 0
		for i, id := range ids {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			got, err := imports.PublicSpotify(ctx, client, embed, imports.SpotifyTrack, id)
			if err != nil {
				unread++
			} else {
				list.Tracks = append(list.Tracks, got.Tracks...)
			}
			report("Reading the Spotify songs", i+1, len(ids))
		}
		return a.playlistOf(ctx, report, list, unread, note)
	})
}

// playlistOf finds the songs of a list on YouTube Music and makes a playlist
// of them; it is the rest of a fetch.
func (a *App) playlistOf(ctx context.Context, report progress, list imports.List, unread int, note string) (func() string, error) {
	if len(list.Tracks) == 0 {
		return nil, errors.New("none of its songs could be read")
	}
	matched, lost, err := a.match(ctx, report, []imports.List{list})
	if err != nil {
		return nil, err
	}
	songs := matched[0].songs
	if len(songs) == 0 && toCheck(matched) == 0 {
		return nil, errors.New("none of its songs could be found")
	}
	return func() string {
		a.keepUnsure(matched)
		a.imports.link = ""
		a.imports.note = strings.TrimSpace(note + " " + list.Note + " " + notFound(lost+unread))
		if len(songs) == 0 {
			return notAsked(checkLater("Nothing was certain enough to add", toCheck(matched)), matched)
		}
		id := a.lib.ImportPlaylist(list.Name, list.Source, a.addSongs(songs))
		a.changed()
		a.openPlaylist(id)
		return notAsked(checkLater(leftOut("Added “"+list.Name+"”, "+count(len(songs), "song", "songs"), lost+unread), toCheck(matched)), matched)
	}, nil
}

// A table of songs larger than this is not a playlist.
const csvLimit = 4 << 20

// importCSV makes a playlist of a table of songs, as export tools write.
func (a *App) importCSV(path string) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	a.fetchInto("Reading the playlist file", false, func(ctx context.Context, report progress) (func() string, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, csvLimit+1))
		if err != nil {
			return nil, err
		}
		if len(data) > csvLimit {
			return nil, errors.New("that file is too large to be a playlist")
		}
		// Exportify names its files with underscores for spaces.
		list, err := imports.ReadCSV(strings.ReplaceAll(name, "_", " "), data)
		if err != nil {
			return nil, err
		}
		list.Source = "csv:" + strings.ToLower(name)
		return a.playlistOf(ctx, report, list, 0, "")
	})
}

// pageSharing is the Save and Share buttons of an online playlist or album.
func (a *App) pageSharing(c *ui.Context, s theme.Scheme, item ytm.Item, page ytm.Page) {
	var link string
	switch item.Kind {
	case ytm.Playlist:
		id := strings.TrimPrefix(item.BrowseID, "VL")
		link = youtubeList + id
		source := "ytm:VL" + id
		saved := slices.ContainsFunc(a.lib.Playlists(), func(p library.Playlist) bool { return p.Source == source })
		label := "Save"
		if saved {
			label = "Update saved copy"
		}
		if button(c, "web-keep", label, nil, s.SurfaceHighest, s.OnSurface).Clicked() {
			name := page.Title
			if name == "" {
				name = item.Title
			}
			if a.lib.ImportPlaylist(name, source, a.addSongs(page.Songs())) != 0 {
				a.changed()
				a.say("Saved to your playlists")
			}
		}
	case ytm.Album:
		link = "https://music.youtube.com/browse/" + item.BrowseID
	default:
		return
	}
	if button(c, "web-link", "Share", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
		c.WriteClipboard(link)
		a.say("Link copied")
	}
}
