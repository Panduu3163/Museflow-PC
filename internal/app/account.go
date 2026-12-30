package app

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/signin"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// vault keeps the session between runs.
type vault interface {
	Save(cookie string) error
	Load() (string, error)
	Delete() error
}

type accountState struct {
	// window opens the browser to sign in and returns the session cookie.
	window func(ctx context.Context) (string, error)
	vault  vault

	signed bool
	// lapsed: a session is kept but YouTube did not accept it.
	lapsed  bool
	who     ytm.Account
	waiting bool // for the browser window
	stop    context.CancelFunc
	problem string
	attempt int
	// raise brings the app's window forward.
	raise func()

	shelf   int
	shelves [4]loaded[[]ytm.Item]
}

var shelfNames = []string{"Liked songs", "Saved playlists", "Saved albums", "Followed artists"}

// canSignIn says whether signing in is possible here.
func (a *App) canSignIn() bool { return a.web() && a.account.window != nil && a.account.vault != nil }

func (a *App) signIn() {
	if !a.canSignIn() || a.account.waiting {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	a.account.attempt++
	attempt := a.account.attempt
	a.account.waiting, a.account.stop, a.account.problem = true, stop, ""
	window, keep := a.account.window, a.account.vault
	a.spawn(func() {
		defer stop()
		cookie, err := window(ctx)
		var who ytm.Account
		if err == nil {
			err = a.yt.SetSession(cookie)
		}
		if err == nil {
			check, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			who, err = a.yt.Account(check)
		}
		if err == nil {
			err = keep.Save(cookie)
		}
		if err != nil {
			a.yt.SetSession("")
		}
		a.update(func() {
			if a.account.attempt != attempt {
				return // cancelled
			}
			a.account.waiting, a.account.stop = false, nil
			if err != nil {
				a.account.problem = err.Error()
				return
			}
			log.Print("signed in")
			a.account.signed, a.account.lapsed, a.account.who = true, false, who
			a.accountChanged()
			a.say("Signed in as " + who.Name)
			// The browser window was in front; come back to show the result.
			if a.account.raise != nil {
				a.account.raise()
			}
			// Everything the account has is brought over at once.
			if !a.lib.Settings().NoAccountSync {
				a.syncYTM(false)
			}
		})
	})
}

func (a *App) cancelSignIn() {
	if a.account.stop != nil {
		a.account.stop()
	}
	a.account.attempt++
	a.account.waiting, a.account.stop = false, nil
}

// resumeSession signs in again with what was kept from an earlier run.
func (a *App) resumeSession() {
	if a.yt == nil || a.account.vault == nil {
		return
	}
	cookie, err := a.account.vault.Load()
	if errors.Is(err, signin.ErrNone) {
		return
	}
	if err == nil {
		err = a.yt.SetSession(cookie)
	}
	if err != nil {
		log.Printf("restoring the session: %v", err)
		a.account.problem = err.Error()
		return
	}
	a.account.signed, a.account.lapsed, a.account.problem = true, false, ""
	a.accountChanged()
	if a.web() {
		a.checkAccount()
	}
}

func (a *App) checkAccount() {
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		who, err := a.yt.Account(ctx)
		a.update(func() {
			switch {
			case errors.Is(err, ytm.ErrSignedOut):
				// The kept session is not deleted: the user decides that, and
				// the refusal may not last.
				log.Print("account check: YouTube says the session is not signed in")
				a.yt.SetSession("")
				a.account.signed, a.account.lapsed, a.account.who = false, true, ytm.Account{}
				a.account.problem = err.Error()
				a.accountChanged()
				a.say("YouTube Music did not accept your sign-in; see Settings")
			case err != nil:
				// Offline perhaps: the session is kept for later.
				log.Printf("account check: %v", err)
			case a.account.signed:
				log.Print("account check: signed in")
				a.account.who = who
				a.autoSync()
			}
		})
	})
}

func (a *App) forgetSession() {
	if a.yt != nil {
		a.yt.SetSession("")
	}
	if a.account.vault != nil {
		if err := a.account.vault.Delete(); err != nil {
			log.Printf("forgetting the session: %v", err)
			a.say("The saved session could not be deleted: " + err.Error())
		}
	}
	a.account.signed, a.account.lapsed, a.account.who = false, false, ytm.Account{}
	a.accountChanged()
	a.forgetAccountYear()
	a.forgetSavedHome()
}

func (a *App) signOut() {
	a.ask("Sign out?", "MuseFlow forgets your YouTube Music session on this PC. Your local music, likes and playlists stay.", "Sign out", "", false, func(string) {
		log.Print("signed out by the user")
		a.forgetSession()
		a.account.problem = ""
		a.say("Signed out")
	})
}

// accountChanged drops everything that was fetched as somebody else.
func (a *App) accountChanged() {
	a.feed = loaded[ytm.Page]{ticket: a.feed.ticket + 1}
	a.mood = loaded[ytm.Page]{ticket: a.mood.ticket + 1}
	a.chip = 0
	for i := range a.account.shelves {
		a.account.shelves[i] = loaded[[]ytm.Item]{ticket: a.account.shelves[i].ticket + 1}
	}
	if !a.account.signed && a.tab == tabAccount {
		a.tab = tabSongs
	}
}

// syncLike tells the account about a like made here.
func (a *App) syncLike(videoID string, liked bool) {
	if !a.account.signed || !a.web() || videoID == "" || a.lib.Settings().NoLikeSync {
		return
	}
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := a.yt.Rate(ctx, videoID, liked)
		a.update(func() {
			if err != nil {
				a.say("Your like was kept here but not on YouTube Music: " + err.Error())
				return
			}
			// The liked list on the account has changed.
			a.account.shelves[ytm.LikedSongs] = loaded[[]ytm.Item]{ticket: a.account.shelves[ytm.LikedSongs].ticket + 1}
		})
	})
}

func (a *App) loadShelf(shelf int) {
	fetch(a, &a.account.shelves[shelf], func(ctx context.Context) ([]ytm.Item, error) {
		return a.yt.Library(ctx, ytm.Shelf(shelf))
	})
}

// accountPlaylists are the account's playlists that songs can be added to.
func (a *App) accountPlaylists() []ytm.Item {
	var out []ytm.Item
	for _, item := range a.account.shelves[ytm.SavedPlaylists].value {
		if item.Kind == ytm.Playlist && ytm.Editable(item.BrowseID) {
			out = append(out, item)
		}
	}
	return out
}

// change runs one change to the account and says how it went.
func (a *App) change(done string, run func(ctx context.Context) error, after func()) {
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := run(ctx)
		a.update(func() {
			if err != nil {
				a.say(err.Error())
				return
			}
			if after != nil {
				after()
			}
			a.say(done)
		})
	})
}

func (a *App) reloadPlaylists() {
	a.account.shelves[ytm.SavedPlaylists] = loaded[[]ytm.Item]{ticket: a.account.shelves[ytm.SavedPlaylists].ticket + 1}
}

// accountMenu adds "Add to YouTube Music playlist" to an online song's menu,
// and, on a playlist of the account, taking it off.
func (a *App) accountMenu(m *ui.Menu, t library.Track) {
	if !a.account.signed || !a.web() || t.Video == "" {
		return
	}
	video := t.Video
	// The list is asked for when a menu is first opened.
	shelf := &a.account.shelves[ytm.SavedPlaylists]
	if !shelf.started {
		a.loadShelf(int(ytm.SavedPlaylists))
	}
	submenu(m, icons.ListPlus, "Add to YouTube Music playlist", func(sub *ui.Menu) {
		for _, list := range a.accountPlaylists() {
			if sub.Item(list.Title).Chosen() {
				a.change("Added to "+list.Title, func(ctx context.Context) error {
					return a.yt.AddToPlaylist(ctx, list.BrowseID, video)
				}, nil)
			}
		}
		if shelf.busy {
			sub.Item("Loading your playlists…").Disabled(true)
		}
		sub.Separator()
		if sub.Item("New playlist…").Chosen() {
			a.ask("New YouTube Music playlist", "It is private, on your account.", "Create", "", true, func(name string) {
				a.change("Created "+name, func(ctx context.Context) error {
					_, err := a.yt.CreatePlaylist(ctx, name, []string{video})
					return err
				}, a.reloadPlaylists)
			})
		}
	})
	// Only a playlist that can be edited marks its entries.
	p, entry := a.openPlaylistEntry(video)
	if entry != "" && m.Item("Remove from this YouTube Music playlist").Chosen() {
		a.change("Removed from "+p.item.Title, func(ctx context.Context) error {
			return a.yt.RemoveFromPlaylist(ctx, p.item.BrowseID, video, entry)
		}, func() { a.loadPage(p) })
	}
}

// openPlaylistEntry finds the song's entry on the playlist page on screen.
func (a *App) openPlaylistEntry(video string) (*webPage, string) {
	if a.page != pageWeb || len(a.pages) == 0 {
		return nil, ""
	}
	p := a.pages[len(a.pages)-1]
	if p.item.Kind != ytm.Playlist || !ytm.Editable(p.item.BrowseID) {
		return nil, ""
	}
	for _, item := range p.data.value.Songs() {
		if item.VideoID == video {
			return p, item.SetID
		}
	}
	return nil, ""
}

// accountShelves is the library tab of the signed-in account.
func (a *App) accountShelves(c *ui.Context, s theme.Scheme) {
	found := &a.account.shelves[a.account.shelf]
	if !found.started && a.web() {
		a.loadShelf(a.account.shelf)
	}
	lines := []entry{
		{"shelves", func() {
			ui.Row(c.Key("shelves")).Gap(6).Padding(0, pagePad, 10, pagePad).AlignItems(ui.Center).Children(func() {
				for i, name := range shelfNames {
					if smallChip(c, s, "shelf-"+name, name, a.account.shelf == i) {
						a.account.shelf = i
					}
				}
				ui.Box(c).Grow(1)
				if iconButton(c, "shelf-reload", "Reload from YouTube Music", icons.ArrowClockwise, 32, s.OnSurfaceVariant, ui.Transparent).Clicked() {
					a.loadShelf(a.account.shelf)
				}
			})
		}},
	}
	items := found.value
	switch {
	case !a.web():
		lines = append(lines, entry{"off", func() { note(c, s, "Online music is turned off.") }})
	case found.busy:
		lines = append(lines, entry{"waiting", func() { a.waiting(c, s, 340) }})
	case found.problem != "":
		shelf := a.account.shelf
		lines = append(lines, entry{"failed", func() { a.failed(c, s, found.problem, func() { a.loadShelf(shelf) }) }})
	case len(items) == 0:
		lines = append(lines, entry{"none", func() { note(c, s, "Nothing here on your account yet.") }})
	default:
		ids := a.songIDs(items)
		if len(ids) > 0 {
			lines = append(lines, entry{"play-all", func() {
				ui.Row(c).Gap(10).Padding(0, pagePad, 10, pagePad).Children(func() {
					if button(c, "shelf-play", "Play all", icons.PlayFill, s.Primary, s.OnPrimary).Clicked() {
						a.playList(ids, 0)
					}
					if button(c, "shelf-shuffle", "Shuffle", icons.Shuffle, s.SurfaceHighest, s.OnSurface).Clicked() {
						a.playList(a.shuffled(ids), 0)
					}
					a.bulkButton(c, s, "shelf-download", ids)
				})
			}})
		}
		song := 0
		for _, item := range items {
			key := item.VideoID + item.BrowseID
			if item.Kind == ytm.Song {
				at := song
				song++
				lines = append(lines, entry{key, func() { a.songRow(c, s, ids, at) }})
				continue
			}
			lines = append(lines, entry{key, func() { a.itemRow(c, s, item) }})
		}
	}
	a.libraryLines(c, s, float32(len(lines))*songRowHeight, lines)
}

// accountCard is the account part of Settings.
func (a *App) accountCard(c *ui.Context, s theme.Scheme) {
	switch {
	case a.account.signed:
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			a.avatar(c, s, 48)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
				name := a.account.who.Name
				if name == "" {
					name = "Signed in"
				}
				line(c, name, 15, 800, s.OnSurface)
				line(c, a.account.who.Handle, 12.5, 500, s.OnSurfaceVariant)
			})
			if button(c, "sign-out", "Sign out", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
				a.signOut()
			}
		})
	case a.account.waiting:
		a.loader(c, s, "loader", 36)
		text(c, "Sign in to Google in the window that opened. It closes by itself when you reach YouTube Music.", 14, 700, s.OnSurface)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if button(c, "cancel-sign-in", "Cancel", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
				a.cancelSignIn()
			}
		})
	default:
		text(c, "Sign in for your own home screen, your library and your likes. A separate Edge or Chrome window opens: sign in there, and it closes when you are done. MuseFlow never sees your password; it keeps the YouTube session, encrypted, on this PC.", 13.5, 500, s.OnSurfaceVariant)
		if a.account.problem != "" {
			first, size := utf8.DecodeRuneInString(a.account.problem)
			text(c, string(unicode.ToUpper(first))+a.account.problem[size:], 13, 600, rose)
		}
		ui.Row(c).Gap(10).Wrap().Children(func() {
			if !a.web() {
				text(c, "Turn online music on to sign in.", 13, 600, s.OnSurfaceVariant)
				return
			}
			if button(c, "sign-in", "Sign in to YouTube Music", icons.UserCircle, s.Primary, s.OnPrimary).Clicked() {
				a.signIn()
			}
			if a.account.lapsed {
				if button(c, "retry-session", "Try the saved sign-in again", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.resumeSession()
				}
				if button(c, "forget-session", "Forget it", nil, ui.Transparent, s.OnSurface).Clicked() {
					a.signOut()
				}
			}
		})
	}
}

// avatar is the account's picture, or a person.
func (a *App) avatar(c *ui.Context, s theme.Scheme, size float32) {
	if a.account.who.Photo == "" {
		ui.Box(c).Size(size, size).Radius(size / 2).Center().Background(s.PrimaryContainer).Shrink(0).Children(func() {
			ui.Icon(c, icons.UserCircle).FontSize(size * 0.6).TextColor(s.OnPrimaryContainer)
		})
		return
	}
	title, _, _ := strings.Cut(a.account.who.Name, " ")
	a.cover(c, cardArt(ytm.Item{BrowseID: "account", Title: title, Thumbnail: a.account.who.Photo}), size, size, size/2, 128)
}
