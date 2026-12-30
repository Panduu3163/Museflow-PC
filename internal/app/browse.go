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

// webPage is an artist, album or playlist opened from YouTube Music.
type webPage struct {
	item ytm.Item
	data loaded[ytm.Page]
	list ui.ListState
}

// entry is one line of a long page: a heading, a song, a row of cards. Lines
// are drawn only while in view.
type entry struct {
	key  string
	draw func()
}

func (a *App) entries(c *ui.Context, key string, state *ui.ListState, lines []entry) {
	lines = append(lines, entry{"end", func() { ui.Box(c).Height(a.clearance()) }})
	state.Key = func(i int) any { return lines[i].key }
	ui.List(c.Key(key), state, len(lines), func(i int) {
		if i < len(lines) {
			lines[i].draw()
		}
	}).Grow(1).MinHeight(0)
}

// libraryLines is a library tab made of lines of different kinds.
func (a *App) libraryLines(c *ui.Context, s theme.Scheme, height float32, lines []entry) {
	a.libraryList(c, s, len(lines), height, -1, nil, func(i int) any { return lines[i].key }, func(i int) {
		if i < len(lines) {
			lines[i].draw()
		}
	})
}

// cardArt stands in for a track where only a web picture is known.
func cardArt(item ytm.Item) library.Track {
	return library.Track{Video: item.VideoID + item.BrowseID, Art: item.Thumbnail, Title: item.Title}
}

func (a *App) openOnline(item ytm.Item) {
	if !a.web() {
		a.say("Online music is turned off")
		return
	}
	if a.page != pageWeb {
		if a.page <= pageSettings {
			a.cameFrom = a.page
		}
		a.pages = nil
	}
	p := &webPage{item: item}
	a.pages = append(a.pages, p)
	if len(a.pages) > 20 {
		a.pages = a.pages[1:]
	}
	a.page = pageWeb
	a.filter = nil
	if a.now.open {
		a.now.closing = true
	}
	a.loadPage(p)
}

func (a *App) loadPage(p *webPage) {
	fetch(a, &p.data, func(ctx context.Context) (ytm.Page, error) { return a.readPage(ctx, p.item) })
}

// readPage fetches a page and gives an album's songs the album's cover and
// name, which its rows leave out.
func (a *App) readPage(ctx context.Context, item ytm.Item) (ytm.Page, error) {
	page, err := a.yt.Open(ctx, item.BrowseID)
	if err != nil {
		return page, err
	}
	if page.Title == "" {
		page.Title = item.Title
	}
	if page.Thumbnail == "" {
		page.Thumbnail = item.Thumbnail
	}
	if item.Kind == ytm.Album {
		for i := range page.Sections {
			for j := range page.Sections[i].Items {
				song := &page.Sections[i].Items[j]
				if song.Kind == ytm.Song && song.Thumbnail == "" {
					song.Thumbnail, song.Album, song.AlbumID = page.Thumbnail, page.Title, item.BrowseID
				}
			}
		}
	}
	return page, nil
}

// back leaves the open page for the one before it.
func (a *App) back() {
	if len(a.pages) > 0 {
		a.pages = a.pages[:len(a.pages)-1]
	}
	if len(a.pages) == 0 {
		a.page = a.cameFrom
	}
}

// playItem is the play button of a card: a song starts, anything else is read
// and then played from its top.
func (a *App) playItem(item ytm.Item) {
	if item.Kind == ytm.Song {
		a.playSong(item)
		return
	}
	if !a.web() {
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
			a.playList(a.songIDs(page.Songs()), 0)
		})
	})
}

// playSong plays one online song; similar ones follow it.
func (a *App) playSong(item ytm.Item) {
	id := a.songID(item)
	a.playCard([]int{id}, id)
}

// itemRow lists an album, artist or playlist.
func (a *App) itemRow(c *ui.Context, s theme.Scheme, item ytm.Item) {
	row := ui.ButtonBase(c.Key("item-"+item.BrowseID)).Row().Height(68).Gap(14).Padding(0, 12, 0, 12).Margin(0, pagePad-12).
		AlignItems(ui.Center).Radius(theme.RadiusMedium).Cursor(ui.CursorPointer).Label(item.Title)
	row.Background(state(row, ui.Transparent, s.OnSurface))
	if item.Kind != ytm.Song {
		a.rightMenu(c, row, a.onlineMenu(c, item))
	}
	row.Children(func() {
		radius := float32(theme.RadiusSmall)
		if item.Kind == ytm.Artist {
			radius = 26
		}
		a.cover(c, cardArt(item), 52, 52, radius, 128)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
			line(c, item.Title, 14.5, 700, s.OnSurface)
			line(c, item.Subtitle, 12.5, 500, s.OnSurfaceVariant)
		})
		ui.Icon(c, icons.CaretRight).FontSize(16).TextColor(s.OnSurfaceVariant)
	})
	if row.Clicked() {
		a.openOnline(item)
	}
}

func (a *App) itemCard(c *ui.Context, s theme.Scheme, key string, item ytm.Item) {
	round := item.Kind == ytm.Artist
	size := float32(172)
	if round {
		size = 156
	}
	subtitle := item.Subtitle
	if subtitle == "" {
		subtitle = item.Artist
	}
	menu := a.onlineMenu(c, item)
	if item.Kind == ytm.Song {
		menu = func(m *ui.Menu) {
			if t, ok := a.track(a.songID(item)); ok {
				a.menuHead(c, m, t, t.Title, t.Artist, false)
				a.songMenu(m, t)
			}
		}
	}
	open, play := a.card(c, s, key+item.VideoID+item.BrowseID, item.Title, subtitle, cardArt(item), size, round, menu)
	switch {
	case play:
		a.playItem(item)
	case open && item.Kind == ytm.Song:
		a.playSong(item)
	case open:
		a.openOnline(item)
	}
}

// webShelf is a row of online cards.
func (a *App) webShelf(c *ui.Context, s theme.Scheme, key string, section ytm.Section) {
	items := section.Items[:min(shelfLimit, len(section.Items))]
	title := section.Title
	if title == "" {
		title = "More like this"
	}
	a.shelf(c, s, key, title, len(items), func(i int) { a.itemCard(c, s, key, items[i]) })
}

func heading(c *ui.Context, s theme.Scheme, title string) {
	ui.Box(c).Padding(18, pagePad, 6, pagePad).Children(func() { line(c, title, 21, 800, s.OnSurface) })
}

func (a *App) failed(c *ui.Context, s theme.Scheme, problem string, retry func()) {
	ui.Column(c.Key("failed")).Gap(12).AlignItems(ui.Start).Padding(20, pagePad, 20, pagePad).Children(func() {
		text(c, problem, 14, 600, s.OnSurfaceVariant)
		if button(c, "retry", "Try again", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
			retry()
		}
	})
}

// webView draws the open artist, album or playlist.
func (a *App) webView(c *ui.Context, s theme.Scheme) {
	if len(a.pages) == 0 {
		return
	}
	p := a.pages[len(a.pages)-1]
	ui.Row(c.Key("web-header")).Height(64 - (titleStrip(c)-sheetMargin)/2).Shrink(0).PaddingLeft(pagePad - 8).PaddingRight(pagePad).
		Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
		if iconButton(c, "back", "Back", icons.CaretLeft, 40, s.OnSurface, s.SurfaceHigh).Clicked() {
			a.back()
		}
		line(c, p.item.Title, 16, 800, s.OnSurface).Grow(1)
	})
	switch {
	case p.data.busy:
		a.waiting(c, s, 420)
		return
	case p.data.problem != "":
		a.failed(c, s, p.data.problem, func() { a.loadPage(p) })
		return
	}
	page := p.data.value
	ids := a.songIDs(page.Songs())
	lines := []entry{{"hero", func() { a.webHero(c, s, p.item, page, ids) }}}
	listed := false
	for n, section := range page.Sections {
		allSongs := !slices.ContainsFunc(section.Items, func(i ytm.Item) bool { return i.Kind != ytm.Song })
		// The first list of songs is a list; later rows are cards.
		if allSongs && !listed {
			listed = true
			if section.Title != "" {
				lines = append(lines, entry{"h" + itoa(n), func() { heading(c, s, section.Title) }})
			}
			songs := a.songIDs(section.Items)
			for i := range songs {
				lines = append(lines, entry{itoa(n) + "-" + itoa(i), func() { a.songRow(c, s, songs, i) }})
			}
			continue
		}
		lines = append(lines, entry{"s" + itoa(n), func() {
			ui.Box(c).PaddingY(10).Children(func() { a.webShelf(c, s, "web"+p.item.BrowseID+itoa(n), section) })
		}})
	}
	a.entries(c, "web-"+p.item.BrowseID, &p.list, lines)
}

func (a *App) webHero(c *ui.Context, s theme.Scheme, item ytm.Item, page ytm.Page, ids []int) {
	size, radius := float32(208), float32(theme.RadiusXL)
	if item.Kind == ytm.Artist {
		radius = size / 2
	}
	ui.Row(c).Gap(26).Padding(6, pagePad, 14, pagePad).AlignItems(ui.End).Children(func() {
		art := cardArt(item)
		art.Art = page.Thumbnail
		a.lands(c, a.cover(c, art, size, size, radius, 640).Shadow(0, 14, 40, 0, black.Alpha(0.4)))
		ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
			ui.Box(c).Radius(4).Padding(3, 9, 3, 9).Background(tileLocal).AlignSelf(ui.Start).Children(func() {
				line(c, upper(string(item.Kind)), 11, 800, tileInk).LetterSpacing(1)
			})
			poster(c, page.Title, 48, s.OnSurface)
			if page.Subtitle != "" {
				line(c, strings.Trim(page.Subtitle, " •"), 14, 600, s.OnSurfaceVariant)
			}
			ui.Row(c).Gap(10).Padding(8, 0, 0, 0).Children(func() {
				if len(ids) == 0 {
					return
				}
				if button(c, "web-play", "Play", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() {
					a.playList(ids, 0)
				}
				if button(c, "web-shuffle", "Shuffle", icons.Shuffle, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.playList(a.shuffled(ids), 0)
				}
				if button(c, "web-radio", "Radio", icons.VinylRecord, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.startRadio(ids[0])
				}
				if item.Kind == ytm.Album || item.Kind == ytm.Playlist {
					a.bulkButton(c, s, "web-download", ids)
				}
				a.followButton(c, s, item, page)
				a.pageSharing(c, s, item, page)
			})
		})
	})
}
