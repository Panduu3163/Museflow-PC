package app

import (
	"cmp"
	"github.com/egoist/mygo/ui"
	"time"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

var tabNames = []string{"Songs", "Albums", "Artists", "Liked", "Recent", "Top", "Playlists", "Downloads"}

// tabIDs are the songs a library tab lists.
func (a *App) tabIDs() []int {
	if a.filter != nil {
		return a.filter.ids
	}
	switch a.tab {
	case tabLiked:
		return a.lists.liked
	case tabRecent:
		return a.lists.played
	case tabTop:
		return a.lists.top[:min(50, len(a.lists.top))]
	case tabDownloads:
		return a.lists.downloads
	}
	if a.tab == tabSongs && len(a.lists.onPC) > 0 && len(a.lists.online) > 0 {
		switch a.shownFrom {
		case 1:
			return a.lists.onPC
		case 2:
			return a.lists.online
		}
	}
	return a.lists.all
}

// libraryTabs are the tabs on offer; the account's only while signed in.
func (a *App) libraryTabs() []string {
	// The account's tab comes before Following in the numbering, so its name
	// is left out while nobody is signed in.
	names := append(tabNames[:len(tabNames):len(tabNames)], "YouTube Music", "Following")
	return names
}

func (a *App) libraryPage(c *ui.Context, s theme.Scheme) {
	title := "Library"
	a.header(c, s, title, func() {
		toolbar(c, s, "library-tools", func() {
			if iconButton(c, "library-search", "Search your music", icons.MagnifyingGlass, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.navigate(pageSearch)
				a.focusSearch = true
			}
			if iconButton(c, "library-import", "Import", icons.Download, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.openImport()
			}
			if iconButton(c, "library-new", "New playlist", icons.ListPlus, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.newPlaylist(nil)
			}
		})
		a.dropMenu(c, button(c, "library-add", "Add music", icons.FolderPlus, s.Primary, s.OnPrimary).Height(44), func(m *ui.Menu) {
			if menuEntry(m, icons.FolderPlus, "From this PC: a music folder").Chosen() {
				a.addFolder()
			}
			if menuEntry(m, icons.Plus, "From a link, share code or file").Chosen() {
				a.openAdding()
			}
		})
	})

	if a.tab == tabAccount && a.filter == nil && a.account.signed {
		a.accountShelves(c, s)
		return
	}
	if a.tab == tabFollowing && a.filter == nil {
		a.followingTab(c, s)
		return
	}

	var ids []int
	var groups []group
	round := false
	switch {
	case a.filter != nil:
		ids = a.filter.ids
	case a.tab == tabAlbums:
		groups = a.lists.albums
	case a.tab == tabArtists:
		groups, round = a.lists.artists, true
	case a.tab == tabPlaylists:
		groups = a.lists.playlists
	default:
		ids = a.matching(a.tabIDs())
	}
	// A list of songs has a bar of controls that stays while it scrolls.
	bar := a.filter == nil && groups == nil && len(a.tabIDs()) > 0

	// Cards per row follows the width of the window.
	width, _ := c.Size()
	inner := width - railWidth - 8 - 2*pagePad
	const cardSize, gap = 172, 18
	columns := max(2, int((inner+gap)/(cardSize+gap)))
	rows := len(ids)
	if groups != nil {
		rows = (len(groups) + columns - 1) / columns
		ids = nil
	}
	empty := rows == 0

	// first is the row the songs or cards begin at, under the bar.
	first := 0
	if bar {
		first = 1
	}
	count := first + rows
	if empty {
		count = first + 1
	}
	// About how tall the rows are, for holding the scroll across tabs.
	l := &a.inLibrary
	height, measure := float32(rows)*songRowHeight, (*float32)(nil)
	if groups != nil {
		height, measure = float32(rows)*l.cardHeight(), &l.card
	}
	sticky := -1
	if bar {
		sticky, height = 0, height+l.barHeight()
	}
	a.libraryList(c, s, count, height, sticky, measure, func(i int) any {
		switch {
		case bar && i == 0:
			return "bar"
		case groups != nil:
			return "grid-" + itoa(i)
		case i-first >= 0 && i-first < len(ids):
			return ids[i-first]
		}
		return "empty"
	}, func(i int) {
		switch {
		case bar && i == 0:
			a.listBar(c, s, ids)
		case empty:
			message := a.emptyText()
			if a.listFilter != "" && bar {
				message = "Nothing here matches “" + a.listFilter + "”."
			}
			text(c, message, 14, 500, s.OnSurfaceVariant).Padding(24, pagePad, 24, pagePad)
		case groups != nil:
			start := (i - first) * columns
			ui.Row(c).Gap(gap).PaddingX(pagePad).Padding(8, pagePad, 14, pagePad).AlignItems(ui.Start).Children(func() {
				for j := start; j < min(start+columns, len(groups)); j++ {
					a.groupCard(c, s, groups[j], round, cardSize)
				}
			})
		default:
			a.songRow(c, s, ids, i-first)
		}
	})
}

// songRowHeight is what songRow sets. A row of cards and the bar over a list
// are measured as they are drawn; until then a little less than they are is
// taken, which costs no more than a little room under a short list.
const songRowHeight = 64

func (l *libraryState) cardHeight() float32 { return cmp.Or(l.card, 180) }
func (l *libraryState) barHeight() float32  { return cmp.Or(l.bar, 48) }

// libraryState is what keeps the tiles and tabs still from one tab to the next.
type libraryState struct {
	// view is the tab or opened collection on screen, and since when.
	view   string
	opened string
	since  time.Time
	// scrolled is how far the list has moved under its top, and head the
	// height of the tiles and tabs, as last drawn.
	scrolled, head, room float32
	// card and bar are the heights last drawn of a row of cards and of the bar.
	card, bar float32
}

// tabFade is how long the rows of a newly chosen tab take to arrive.
const tabFade = 220 * time.Millisecond

// libraryList draws a library tab: the tiles and tabs, which stay where they
// are, and under them the tab's rows, which fade up when the tab changes.
// sticky is the row that stays at the top while scrolling, or -1.
func (a *App) libraryList(c *ui.Context, s theme.Scheme, count int, height float32, sticky int, measure *float32, key func(i int) any, draw func(i int)) {
	l := &a.inLibrary
	view, opened := itoa(int(a.tab)), ""
	if a.filter != nil {
		opened = a.kind + "\x00" + a.filter.name + "\x00" + a.filter.detail
		view += opened
	}
	if view != l.view {
		if l.view != "" {
			l.since = c.Now()
		}
		// An album or playlist opens at its top.
		if opened != l.opened {
			a.songs, l.scrolled = ui.ListState{}, 0
		}
		l.view, l.opened = view, opened
	}
	come := float32(1)
	if !a.still(c) && !l.since.IsZero() {
		if passed := c.Now().Sub(l.since); passed < tabFade {
			come = ui.EaseOut(float32(passed) / float32(tabFade))
			c.AnimationFrame()
		}
	}
	// A tab with few rows still reaches as far down as the list was scrolled,
	// so that the tabs do not drop back when it is chosen.
	room := max(a.clearance(), l.scrolled+l.room-l.head-height)

	a.songs.Key = func(i int) any {
		switch {
		case i == 0:
			return "head"
		case i > count:
			return "end"
		}
		return key(i - 1)
	}
	a.songs.Header = func(i int) bool { return sticky >= 0 && i == sticky+1 }
	ui.Column(c.Key("library-body")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		var head ui.Element
		var shown bool
		list := ui.List(c, &a.songs, count+2, func(i int) {
			switch {
			case i == 0:
				head, shown = ui.Column(c).AlignItems(ui.Stretch), true
				head.Children(func() { a.libraryHead(c, s) })
			case i > count:
				ui.Box(c).Height(room)
			default:
				row := ui.Column(c).AlignItems(ui.Stretch)
				if come < 1 {
					row.Opacity(come).Translate(0, (1-come)*10)
				}
				row.Children(func() { draw(i - 1) })
				into := measure
				if i == sticky+1 && sticky >= 0 {
					into = &l.bar
				}
				if into != nil {
					if box := row.LayoutBounds(); box.H > 0 {
						*into = box.H
					}
				}
			}
		}).Grow(1).MinHeight(0)
		area := list.LayoutBounds()
		if area.H > 0 {
			l.room = area.H
		}
		if shown {
			if box := head.LayoutBounds(); box.H > 0 {
				l.head, l.scrolled = box.H, max(0, area.Y-box.Y)
			}
		}
	})
}

func (a *App) emptyText() string {
	switch {
	case len(a.tracks) == 0 && a.tab != tabDownloads && a.tab != tabPlaylists:
		return "Nothing here yet. Use Add music to choose a folder."
	case a.tab == tabLiked:
		return "Press the heart on a song to keep it here."
	case a.filter != nil && a.kind == "Playlist":
		return "This playlist is empty. Use “Add to playlist” on any song."
	case a.tab == tabPlaylists:
		return "Make a playlist with New playlist, or drop a .m3u file here."
	case a.tab == tabDownloads:
		return "Choose Download on an online song to keep it for listening without the internet."
	case a.tab == tabRecent || a.tab == tabTop:
		return "Play something and it will show up here."
	case a.tab == tabSongs:
		return "Like a song or add it to a playlist to keep it here."
	}
	return "Nothing here yet."
}

// cover1 is a track to picture a group with; an empty playlist has none,
// and gets a tile coloured by its name.
func (a *App) cover1(g group) library.Track {
	if len(g.ids) > 0 {
		if t, ok := a.track(g.ids[0]); ok {
			return t
		}
	}
	return library.Track{Title: g.name}
}

func (a *App) groupCard(c *ui.Context, s theme.Scheme, g group, round bool, size float32) {
	t := a.cover1(g)
	kind, detail := "Album", g.detail
	switch {
	case g.id != 0:
		kind, detail = "Playlist", songs(len(g.ids))
	case round:
		kind, detail = "Artist", songs(len(g.ids))
	}
	over := func() {}
	if g.id != 0 {
		over = a.mosaic(c, g.ids, size)
	}
	// Two albums may share a name and a singer; the first song tells them apart.
	key := kind + g.name + "\x00" + g.detail
	if len(g.ids) > 0 {
		key += "\x00" + itoa(g.ids[0])
	}
	open, play := a.card(c, s, key, g.name, detail, t, size, round, a.groupMenu(c, g, round), over)
	switch {
	case play:
		a.playList(g.ids, 0)
	case open:
		a.open(kind, g)
	}
}

// libraryHead is the Android library's coloured tiles and chips, or the
// header of an opened album or artist.
func (a *App) libraryHead(c *ui.Context, s theme.Scheme) {
	if a.filter != nil {
		a.collectionHead(c, s)
		return
	}
	ui.Column(c).Gap(18).Padding(2, pagePad, 14, pagePad).Children(func() {
		ui.Row(c).Gap(12).Height(172).AlignItems(ui.Stretch).Children(func() {
			a.bigTile(c, s, "Liked", len(a.lists.liked), tileLiked, white, tabLiked, a.lists.liked)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(12).Children(func() {
				a.smallTile(c, s, "Your songs", songs(len(a.lists.all)), tileLocal, tileInk, tabSongs, nil)
				a.smallTile(c, s, "Albums", albumCount(len(a.lists.albums)), s.SurfaceHigh, s.OnSurface, tabAlbums, a.lists.recent)
			})
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(12).Children(func() {
				a.smallTile(c, s, "Top 50", "Most played", s.SurfaceHigh, s.OnSurface, tabTop, a.lists.top)
				a.smallTile(c, s, "Recent", itoa(len(a.lists.played))+" played", s.SurfaceHigh, s.OnSurface, tabRecent, a.lists.played)
			})
		})
		a.tabStrip(c, s)
	})
}

func (a *App) bigTile(c *ui.Context, s theme.Scheme, label string, count int, fill, ink ui.Color, tab libraryTab, ids []int) {
	tile := ui.ButtonBase(c.Key("tile-"+label)).Column().Grow(1.3).Basis(0).MinWidth(0).AlignItems(ui.Start).Padding(14, 20, 14, 20).
		Radius(theme.RadiusLarge).Clip().Cursor(ui.CursorPointer).Label(label)
	tile.Background(state(tile, fill, ink))
	tile.Children(func() {
		line(c, "LIKED", 12, 800, ink).LetterSpacing(1.2)
		poster(c, itoa(count), 64, ink)
		word := "songs you love"
		if count == 1 {
			word = "song you love"
		}
		line(c, word, 13, 700, ink.Alpha(0.9))
		a.peek(c, ids, 3)
	})
	if tile.Clicked() {
		a.tab, a.listFilter = tab, ""
	}
}

func (a *App) smallTile(c *ui.Context, s theme.Scheme, label, value string, fill, ink ui.Color, tab libraryTab, ids []int) {
	tile := ui.ButtonBase(c.Key("tile-"+label)).Column().Grow(1).Basis(0).MinHeight(0).Justify(ui.Center).
		AlignItems(ui.Start).Padding(10, 18, 10, 18).Gap(2).Radius(theme.RadiusLarge).Clip().Cursor(ui.CursorPointer).Label(label)
	tile.Background(state(tile, fill, ink))
	tile.Children(func() {
		line(c, upper(label), 11.5, 800, ink.Alpha(0.85)).LetterSpacing(1)
		line(c, value, 18, 800, ink)
		a.peek(c, ids, 1)
	})
	if tile.Clicked() {
		a.tab, a.listFilter = tab, ""
	}
}

// peek tucks tilted covers into the corner of a tile.
func (a *App) peek(c *ui.Context, ids []int, n int) {
	for i := min(n, len(ids)) - 1; i >= 0; i-- {
		t, ok := a.track(ids[i])
		if !ok {
			continue
		}
		box := ui.Box(c).Absolute().Right(float32(16 + i*30)).Bottom(-10).PassThrough()
		box.Rotate(float32(9 - i*9))
		box.Children(func() { a.cover(c, t, 66, 66, theme.RadiusSmall, 128) })
	}
}

func (a *App) collectionHead(c *ui.Context, s theme.Scheme) {
	g := a.filter
	t := a.cover1(*g)
	size, radius := float32(208), theme.RadiusXL
	if a.kind == "Artist" {
		radius = size / 2
	}
	total := 0.0
	for _, id := range g.ids {
		if t, ok := a.track(id); ok {
			total += t.Seconds
		}
	}
	ui.Row(c).Gap(26).Padding(8, pagePad, 22, pagePad).AlignItems(ui.End).Children(func() {
		a.lands(c, a.cover(c, t, size, size, radius, 640).Shadow(0, 14, 40, 0, black.Alpha(0.4)))
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Radius(4).Padding(3, 9, 3, 9).Background(tileLocal).AlignSelf(ui.Start).Children(func() {
				line(c, upper(a.kind), 11, 800, tileInk).LetterSpacing(1)
			})
			poster(c, g.name, 52, s.OnSurface)
			detail := songs(len(g.ids)) + " · " + clock(total)
			if g.detail != "" {
				detail = g.detail + " · " + detail
			}
			line(c, detail, 14, 600, s.OnSurfaceVariant)
			ui.Box(c).Height(8)
			ui.Row(c).Gap(10).Children(func() {
				if button(c, "play-all", "Play", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() {
					a.playList(g.ids, 0)
				}
				if button(c, "shuffle-all", "Shuffle", icons.Shuffle, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.playList(a.shuffled(g.ids), 0)
				}
				a.bulkButton(c, s, "download-all", g.ids)
				if a.kind == "Playlist" {
					a.playlistActions(c, s, *g)
				}
				if button(c, "back", "All "+a.kind+"s", icons.CaretLeft, ui.Transparent, s.OnSurfaceVariant).Clicked() {
					switch a.kind {
					case "Artist":
						a.tab = tabArtists
					case "Playlist":
						a.tab = tabPlaylists
					default:
						a.tab = tabAlbums
					}
					a.filter = nil
				}
			})
		})
	})
}

// songRow is one track in a list, with play on hover and a context menu.
func (a *App) songRow(c *ui.Context, s theme.Scheme, ids []int, i int) {
	if i < 0 || i >= len(ids) {
		return
	}
	t, ok := a.track(ids[i])
	if !ok {
		return
	}
	playing := a.isCurrent(t)
	row := ui.Row(c.Key("row")).Height(64).Gap(14).Padding(0, 12, 0, 12).Margin(0, pagePad-12).
		AlignItems(ui.Center).Radius(theme.RadiusMedium)
	a.rightMenu(c, row, a.cardSongMenu(c, t))
	hovered := row.Hovered() || row.FocusWithin()
	fill := ui.Transparent
	if playing {
		fill = s.PrimaryContainer.Alpha(0.45)
	} else if hovered {
		fill = s.OnSurface.Alpha(0.07)
	}
	row.Background(row.AnimateColor("fill", fill, ui.Animation{Duration: 140 * time.Millisecond, NonMotion: true}))
	wide, _ := c.Size()
	row.Children(func() {
		main := ui.ButtonBase(c.Key("song-" + itoa(t.ID))).Row().Grow(1).Basis(0).MinWidth(0).Height(64).Gap(14).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(t.Title)
		held := float32(1)
		if main.Pressed() {
			held = 0.985
		}
		give := row.AnimateTo("held", held, ui.Snappy)
		row.Scale(give, give)
		main.Children(func() {
			a.cover(c, t, 46, 46, theme.RadiusSmall, 128, func() {
				if hovered || playing {
					ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Background(black.Alpha(0.5)).Children(func() {
						switch {
						case playing && a.player.Playing() && !hovered:
							a.equalizerBars(c, 18, white)
						case playing && a.player.Playing():
							ui.Icon(c, icons.PauseFill).FontSize(18).TextColor(white)
						default:
							ui.Icon(c, icons.PlayFill).FontSize(18).TextColor(white)
						}
					})
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
				title := s.OnSurface
				if playing {
					title = s.Primary
				}
				line(c, t.Title, 14, 700, title)
				line(c, t.Artist, 12.5, 500, s.OnSurfaceVariant)
			})
		})
		if wide > 1100 {
			ui.Column(c).Width(220).Shrink(0).AlignItems(ui.Start).Children(func() {
				line(c, albumName(t), 13, 500, s.OnSurfaceVariant)
			})
		}
		heart, color := icons.Heart, s.OnSurfaceVariant
		if t.Liked {
			heart, color = icons.HeartFill, s.Primary
		}
		like := iconButton(c, "like", likeLabel(t), heart, 34, color, ui.Transparent)
		a.heartBurst(c, like, t.ID, s.Primary)
		if !t.Liked && !hovered && !like.FocusVisible() {
			like.Opacity(0)
		}
		length := clock(t.Seconds)
		if t.Seconds == 0 {
			length = ""
		}
		// A song being fetched, or kept on this PC, shows it.
		if phase, done := a.downloadStateOf(t); t.Video != "" && phase != notDownloaded {
			a.downloadGlyph(c, phase, done, 17, s.Primary)
		}
		line(c, length, 12.5, 600, s.OnSurfaceVariant).Width(44).Shrink(0).TextAlign(ui.End)
		more := iconButton(c, "more", "More for "+t.Title, icons.DotsThree, 34, s.OnSurfaceVariant, ui.Transparent)
		a.dropMenu(c, more, a.cardSongMenu(c, t))
		if main.Clicked() {
			a.playFrom(ids, t.ID)
		}
		if like.Clicked() {
			a.like(t.ID)
		}
	})
}

func (a *App) songMenu(m *ui.Menu, t library.Track) {
	if menuEntry(m, iconPlayNext, "Play next").Chosen() {
		a.playNext(t.ID)
	}
	if menuEntry(m, icons.Queue, "Add to queue").Chosen() {
		a.enqueue(t.ID)
	}
	a.songActions(m, t)
}

// songActions are what a song's menu offers wherever the song is: the queue's
// rows and the full player add them to their own.
func (a *App) songActions(m *ui.Menu, t library.Track) {
	a.playlistMenu(m, t)
	a.accountMenu(m, t)
	if t.ID == a.current && menuEntry(m, iconDetails, "Playback details").Chosen() {
		a.details.open = true
	}
	label := "Add to liked songs"
	if t.Liked {
		label = "Remove from liked songs"
	}
	heart := icons.Heart
	if t.Liked {
		heart = icons.HeartFill
	}
	if menuEntry(m, heart, label).Chosen() {
		a.like(t.ID)
	}
	label = "Dislike"
	if a.disliked(t) {
		label = "Remove dislike"
	}
	if menuEntry(m, iconDislike, label).Chosen() {
		a.dislike(t.ID)
	}
	m.Separator()
	if t.Video != "" {
		if menuEntry(m, iconRadio, "Start radio").Chosen() {
			a.startRadio(t.ID)
		}
		if t.File == "" {
			if menuEntry(m, icons.Download, "Download").Chosen() {
				a.download(t.ID)
			}
		} else if menuEntry(m, icons.Trash, "Remove download").Chosen() {
			a.removeDownload(t.ID)
		}
	}
	if artists := a.artistsOf(t); len(artists) > 1 {
		submenu(m, icons.UserCircle, "Go to artist", func(sub *ui.Menu) {
			for _, artist := range artists {
				if sub.Item(artist.Name).Chosen() {
					a.openArtist(t, artist)
				}
			}
		})
	} else if menuEntry(m, icons.UserCircle, "Go to artist").Disabled(t.Video != "" && t.ArtistID == "").Chosen() {
		a.goToArtist(t)
	}
	if menuEntry(m, icons.VinylRecord, "Go to album").Disabled(t.Album == "" || t.Video != "" && t.AlbumID == "").Chosen() {
		a.goToAlbum(t)
	}
	a.copyMenu(m, t)
	if t.Video != "" && menuEntry(m, iconShare, "Share song link").Chosen() {
		a.copyText("https://music.youtube.com/watch?v="+t.Video, "Link")
	}
}

// copyMenu puts a song's name, singer or address on the clipboard.
func (a *App) copyMenu(m *ui.Menu, t library.Track) {
	submenu(m, iconCopy, "Copy", func(sub *ui.Menu) {
		if sub.Item("Title").Chosen() {
			a.copyText(t.Title, "Title")
		}
		if sub.Item("Artist").Disabled(t.Artist == "").Chosen() {
			a.copyText(t.Artist, "Artist")
		}
		if t.Video != "" {
			if sub.Item("Link").Chosen() {
				a.copyText("https://music.youtube.com/watch?v="+t.Video, "Link")
			}
		} else if sub.Item("File location").Chosen() {
			a.copyText(t.Path, "File location")
		}
	})
}

func (a *App) copyText(text, what string) {
	if a.imports.copy == nil {
		return
	}
	a.imports.copy(text)
	a.say(what + " copied")
}

// goToArtist opens the page of the song's first artist.
func (a *App) goToArtist(t library.Track) { a.openArtist(t, a.artistsOf(t)[0]) }

func (a *App) goToAlbum(t library.Track) {
	if t.Video != "" {
		if t.AlbumID != "" {
			a.openOnline(ytm.Item{Kind: ytm.Album, BrowseID: t.AlbumID, Title: t.Album, Thumbnail: t.Art})
		}
		return
	}
	a.openGroupOf("Album", t.Album, t.Artist)
}

func albumName(t library.Track) string {
	if t.Album == "" && t.Video == "" {
		return "Unknown album"
	}
	return t.Album
}

func likeLabel(t library.Track) string {
	if t.Liked {
		return "Unlike " + t.Title
	}
	return "Like " + t.Title
}

func upper(s string) string {
	out := []byte(s)
	for i, b := range out {
		if b >= 'a' && b <= 'z' {
			out[i] = b - 32
		}
	}
	return string(out)
}

func albumCount(n int) string {
	if n == 1 {
		return "1 album"
	}
	return itoa(n) + " albums"
}
