package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Home's sections, in the order of the Android app's: what you were playing,
// what suits you, then what to go back to and what is new.

func greeting(hour int) string {
	switch {
	case hour >= 5 && hour < 12:
		return "Good morning"
	case hour >= 12 && hour < 17:
		return "Good afternoon"
	case hour >= 17 && hour < 22:
		return "Good evening"
	}
	return "Up late"
}

// weekCard greets and tells what the last seven days sounded like.
func (a *App) weekCard(c *ui.Context, s theme.Scheme) {
	found := a.tasteNow()
	card := ui.Row(c.Key("week")).Margin(0, pagePad).Padding(18, 18, 18, 24).Gap(18).Wrap().AlignItems(ui.Center).
		Radius(theme.RadiusXXL).Background(s.SurfaceHigh).Clip()
	move := !a.still(c)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, s.SurfaceHigh, theme.RadiusXXL)
		// A light of the accent's colour wanders behind the words.
		at := float32(0.25)
		if move {
			p.AnimationFrameRate(20)
			t := float32(time.Now().UnixMilli()%24000) / 24000
			at = 0.15 + 0.7*(1-abs32(2*t-1))
		}
		p.Clip(r, theme.RadiusXXL, func() {
			p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: at, Y: 0}, Radius: r.W * 0.45, Oklab: true,
				Stops: []ui.GradientStop{{Color: s.Primary.Alpha(0.28), At: 0}, {Color: s.Primary.Alpha(0), At: 1}}}, 0)
		})
	})
	card.Children(func() {
		ui.Column(c).Grow(1).MinWidth(260).Gap(4).AlignItems(ui.Start).Children(func() {
			line(c, greeting(time.Now().Hour()), 24, 800, s.OnSurface)
			switch {
			case found.weekPlays > 0:
				facts := plays(found.weekPlays) + " of " + songs(found.weekSongs)
				if minutes := int(found.weekMinutes + 0.5); minutes > 0 {
					facts = grouped(minutes) + " minutes · " + facts
				}
				line(c, "This week: "+facts, 13.5, 600, s.OnSurfaceVariant)
				if found.weekArtist != "" {
					line(c, "Mostly "+found.weekArtist, 13.5, 700, s.Primary)
				}
			case len(found.favourites) > 0:
				line(c, grouped(len(a.lists.all))+" songs are waiting. Press play on any of them.", 13.5, 600, s.OnSurfaceVariant)
			default:
				line(c, "Like or play a few songs and this page fills with your taste.", 13.5, 600, s.OnSurfaceVariant)
			}
		})
		ui.Row(c).Gap(10).Wrap().Children(func() {
			if len(a.lists.all) > 0 && button(c, "home-shuffle", "Shuffle my music", icons.Shuffle, s.Primary, s.OnPrimary).Clicked() {
				a.playList(a.shuffled(a.lists.all), 0)
			}
			if found.weekPlays > 0 || len(a.lists.played) > 0 {
				if a.wrappedAccess().open && button(c, "home-replay", "Wrapped", icons.PlayFill, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.openReplay()
				}
				if button(c, "home-stats", "Stats", icons.ChartBar, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.openStats(false)
				}
			}
			if iconButton(c, "home-card-remove", "Remove this card", icons.X, 36, s.OnSurfaceVariant, ui.Transparent).Clicked() {
				a.showHomeCard(false)
				a.say("Removed. Settings, Appearance brings it back.")
			}
		})
	})
}

// showHomeCard puts the greeting card on Home or takes it off.
func (a *App) showHomeCard(show bool) {
	st := a.lib.Settings()
	st.NoHomeCard = !show
	a.lib.SetSettings(st)
	a.save()
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// trackPager is Android's stacked pager: songs in columns of four that move
// sideways.
func (a *App) trackPager(c *ui.Context, s theme.Scheme, key, title string, ids []int) {
	if len(ids) == 0 {
		return
	}
	const rows = 4
	a.shelf(c, s, key, title, (len(ids)+rows-1)/rows, func(column int) {
		ui.Column(c.Key(key + "-" + itoa(column))).Width(360).Shrink(0).Gap(6).Children(func() {
			for i := column * rows; i < min(column*rows+rows, len(ids)); i++ {
				t, ok := a.track(ids[i])
				if !ok {
					continue
				}
				row := ui.ButtonBase(c.Key(key+"-row-"+itoa(t.ID))).Row().Height(58).Gap(12).Padding(0, 8, 0, 8).
					AlignItems(ui.Center).Radius(theme.RadiusMedium).Cursor(ui.CursorPointer).Label("Play " + t.Title)
				row.Background(state(row, ui.Transparent, s.OnSurface))
				pressed(row, 0.98)
				a.rightMenu(c, row, a.cardSongMenu(c, t))
				playing := a.isCurrent(t)
				row.Children(func() {
					a.cover(c, t, 46, 46, theme.RadiusSmall, 128, func() {
						if playing {
							ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Background(black.Alpha(0.5)).Children(func() {
								a.equalizerBars(c, 16, white)
							})
						}
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
						ink := s.OnSurface
						if playing {
							ink = s.Primary
						}
						line(c, t.Title, 13.5, 700, ink)
						line(c, t.Artist, 12, 500, s.OnSurfaceVariant)
					})
				})
				if row.Clicked() {
					a.playCard(ids, t.ID)
				}
			}
		})
	})
}

// artistCircles are the favourite artists, with how much they were played.
func (a *App) artistCircles(c *ui.Context, s theme.Scheme) {
	artists := a.tasteNow().artists
	if len(artists) == 0 {
		return
	}
	a.shelf(c, s, "top-artists", "Your top artists", len(artists), func(i int) {
		artist := artists[i]
		t, ok := a.track(artist.track)
		if !ok {
			return
		}
		// A followed artist has their own photograph.
		for _, f := range a.lists.followed {
			if sameName(f.Name, artist.name) && f.Image != "" {
				t = library.Track{Video: f.ID, Art: f.Image, Title: artist.name}
				break
			}
		}
		detail := songs(len(artist.songs))
		if artist.plays > 0 {
			detail = plays(artist.plays)
		}
		open, play := a.card(c, s, "top-artist-"+artist.name, artist.name, detail, t, 148, true, a.artistMenu(c, group{name: artist.name, ids: artist.songs}, artist.id))
		switch {
		case play:
			a.playList(daily(artist.songs, a.home_.day, i), 0)
		case open && artist.id != "" && a.web():
			a.openOnline(ytm.Item{Kind: ytm.Artist, BrowseID: artist.id, Title: artist.name})
		case open:
			a.open("Artist", group{name: artist.name, ids: artist.songs})
		}
	})
}

// onlineRow is a shelf that is fetched: pale shapes while it comes, nothing if
// it does not.
func (a *App) onlineRow(c *ui.Context, s theme.Scheme, key, title string, from *loaded[[]ytm.Item]) {
	switch {
	case from.busy && len(from.value) == 0:
		ui.Column(c.Key(key + "-waiting")).Gap(10).Children(func() {
			ui.Box(c).PaddingX(pagePad).Children(func() { line(c, title, 21, 800, s.OnSurface) })
			ui.Row(c).Height(172).PaddingX(pagePad).Center().Children(func() { a.loader(c, s, "loader", 44) })
		})
	case len(from.value) > 0:
		a.webShelf(c, s, key, ytm.Section{Title: title, Items: from.value})
	}
}

// yourPlaylists and yourAlbums are on Home the fullest first.
func (a *App) yourPlaylists(c *ui.Context, s theme.Scheme) {
	var lists []group
	for _, g := range a.lists.playlists {
		if len(g.ids) > 0 {
			lists = append(lists, g)
		}
	}
	if len(lists) == 0 {
		return
	}
	a.shelf(c, s, "home-playlists", "Your playlists", min(shelfLimit, len(lists)), func(i int) {
		a.groupCard(c, s, lists[i], false, 172)
	})
}

func (a *App) yourAlbums(c *ui.Context, s theme.Scheme) {
	// An album of one song is only that song.
	var full []group
	for _, g := range a.lists.albums {
		if len(g.ids) > 1 {
			full = append(full, g)
		}
	}
	if len(full) == 0 {
		full = a.lists.albums
	}
	full = slices.Clone(full)
	slices.SortStableFunc(full, func(x, y group) int { return len(y.ids) - len(x.ids) })
	a.groupShelf(c, s, "albums", "Your albums", "Album", full, false)
}

// exploreCards lead to the charts and the new releases.
func (a *App) exploreCards(c *ui.Context, s theme.Scheme) {
	_, wide := cardColumns(c, 440, 14)
	ui.Row(c.Key("explore")).Gap(14).PaddingX(pagePad).Wrap().Children(func() {
		if a.categoryCard(c, "home-charts", "Muse Charts", "What the world is playing, by country", wide, 132) {
			a.openCharts()
		}
		if a.categoryCard(c, "home-drops", "Fresh Drops", "New releases, and yours first", wide, 132) {
			a.openDrops()
		}
	})
}

// personalHome is Home as it suits the listener.
func (a *App) personalHome(c *ui.Context, s theme.Scheme) {
	found := a.tasteNow()
	a.loadPersonal()
	online := a.web()

	if year, on := a.wrappedOnHome(); on {
		a.wrappedBanner(c, s, year)
	} else if !a.lib.Settings().NoHomeCard {
		a.weekCard(c, s)
	}
	a.recommended(c, s)
	a.speedDial(c, s)
	// Signed in, the account's own picks come high, as on the phone.
	if online && a.account.signed {
		a.onlineShelves(c, s, &a.feed, a.loadHome)
	}
	if online {
		a.onlineRow(c, s, "picked", "Picked for you", &a.home_.picks)
	}
	a.mixShelf(c, s)
	a.trackPager(c, s, "on-repeat", "On repeat", found.onRepeat)
	if online {
		a.onlineRow(c, s, "radar", "New from your artists", &a.home_.radar)
	}
	a.artistCircles(c, s)
	a.trackShelf(c, s, "rediscover", "Rediscover", found.rediscover)
	if online {
		for i, row := range a.home_.more {
			a.onlineRow(c, s, "more-"+itoa(i), "More from "+row.name, &row.songs)
		}
	}
	a.trackShelf(c, s, "recent", "Recently added", a.lists.recent)
	a.yourPlaylists(c, s)
	a.yourAlbums(c, s)
	a.collectionShelves(c, s)
	if len(a.lists.liked) > 0 {
		a.trackShelf(c, s, "liked", "Liked songs", a.todays("liked", a.lists.liked, 3))
	}
	if online {
		a.exploreCards(c, s)
		// Without an account YouTube Music's shelves are the same for
		// everyone, so they come last.
		if !a.account.signed {
			a.onlineShelves(c, s, &a.feed, a.loadHome)
		}
	}
}
