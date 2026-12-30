package app

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

// A song by several people shows each name on its own, and each leads to that
// artist.

func creditsOf(item ytm.Item) []library.Credit {
	var out []library.Credit
	for _, c := range item.Artists {
		out = append(out, library.Credit{Name: c.Name, ID: c.ID})
	}
	return out
}

func itemCredits(credits []library.Credit) []ytm.Credit {
	var out []ytm.Credit
	for _, c := range credits {
		out = append(out, ytm.Credit{Name: c.Name, ID: c.ID})
	}
	return out
}

// artistsOf returns the song's artists one by one. An online song saved with
// only a line of names is asked about once, since a name may itself hold a
// comma; until the answer comes it stays one.
func (a *App) artistsOf(t library.Track) []library.Credit {
	if len(t.Artists) > 0 || t.Video == "" || len(library.Names(t.Artist)) < 2 {
		return t.Credits()
	}
	if got, asked := a.credits[t.Video]; asked {
		if len(got) == 0 {
			return []library.Credit{{Name: t.Artist, ID: t.ArtistID}}
		}
		return got
	}
	if !a.web() {
		return []library.Credit{{Name: t.Artist, ID: t.ArtistID}}
	}
	if a.credits == nil {
		a.credits = map[string][]library.Credit{}
	}
	a.credits[t.Video] = nil
	yt := a.yt
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// The radio of a song begins with the song itself.
		items, err := yt.Radio(ctx, t.Video)
		if err != nil {
			log.Printf("artists of %q: %v", t.Title, err)
		}
		a.update(func() {
			i := slices.IndexFunc(items, func(i ytm.Item) bool { return i.VideoID == t.Video })
			var found []library.Credit
			if i >= 0 {
				found = creditsOf(items[i])
			}
			if len(found) == 0 {
				found = t.Credits()
			} else if t.ID > 0 {
				a.lib.SetCredits(t.ID, found)
				a.save()
			}
			a.credits[t.Video] = found
		})
	})
	return []library.Credit{{Name: t.Artist, ID: t.ArtistID}}
}

// moreArtists is the "+2" that lists the artists there was no room for.
func (a *App) moreArtists(c *ui.Context, t library.Track, rest []library.Credit, size float32, ink ui.Color) {
	if len(rest) == 0 {
		return
	}
	label := "+" + itoa(len(rest))
	more := ui.ButtonBase(c.Key("more-artists")).Shrink(0).PaddingX(6).Cursor(ui.CursorPointer).Label(count(len(rest), "more artist", "more artists"))
	more.Children(func() { line(c, label, size, 700, ink) })
	a.dropMenu(c, more, func(m *ui.Menu) {
		for _, artist := range rest {
			if m.Item(artist.Name).Chosen() {
				a.openArtist(t, artist)
			}
		}
	})
}

// openArtist opens one of a song's artists: their page online, or their songs
// on this PC.
func (a *App) openArtist(t library.Track, artist library.Credit) {
	switch {
	case t.Video == "":
		a.openGroupOf("Artist", artist.Name, "")
	case artist.ID != "":
		a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: artist.ID, Title: artist.Name})
	default:
		a.findArtist(artist.Name)
	}
}

// findArtist looks a name up, for an artist known only by it.
func (a *App) findArtist(name string) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	yt := a.yt
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		sections, err := yt.Search(ctx, name, ytm.Artists)
		a.update(func() {
			for _, section := range sections {
				for _, item := range section.Items {
					// Only the very name: another artist's page would mislead.
					if item.Kind == ytm.Artist && strings.EqualFold(item.Title, name) {
						a.openOnline(item)
						return
					}
				}
			}
			if err != nil {
				log.Printf("artist %q: %v", name, err)
			}
			a.say("No artist page found for " + name)
		})
	})
}

// artistLinks writes a song's artists, each a link of its own. Where there is
// little room, most is the number named; the rest are behind a "+2" that lists
// them. Zero names them all.
func (a *App) artistLinks(c *ui.Context, key string, t library.Track, size float32, ink, over ui.Color, most int) {
	artists := a.artistsOf(t)
	var rest []library.Credit
	// One left over takes no more room named than counted.
	if most > 0 && len(artists) > most+1 {
		artists, rest = artists[:most], artists[most:]
	}
	ui.Row(c.Key(key)).Shrink(1).MinWidth(0).Clip().AlignItems(ui.Center).Children(func() {
		defer a.moreArtists(c, t, rest, size, ink)
		for i, artist := range artists {
			// Short of room, the last name gives way first.
			shrink := float32(1)
			if i == len(artists)-1 {
				shrink = 1000
			}
			link := ui.ButtonBase(c.Key(i)).Shrink(shrink).MinWidth(0).Cursor(ui.CursorPointer).Label("Go to " + artist.Name)
			link.Children(func() {
				color := ink
				if link.Hovered() {
					color = over
				}
				name := line(c, artist.Name, size, 600, color).MinWidth(0)
				if link.Hovered() {
					name.Underline()
				}
			})
			if link.Clicked() {
				a.openArtist(t, artist)
			}
			if i < len(artists)-1 {
				// The space must not be one a line may drop at its end.
				line(c, ",\u00a0", size, 600, ink).Shrink(0)
			}
		}
	})
}
