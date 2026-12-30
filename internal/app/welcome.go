package app

import (
	"cmp"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// The first start: what the app is, bringing your music, how it looks, a few
// choices and who makes it, as the phone app's welcome does. Every page can
// be passed by.

var welcomePages = []string{"hello", "music", "look", "choices", "maker"}

type welcomeState struct {
	open bool
	page int
	// way is the direction the page came from.
	way float32
	// since is when the logo first showed, which its one filling counts from.
	since time.Time
	// importAfter opens the import page when the welcome is done.
	importAfter bool
}

// The settings shown on the welcome pages, by their titles.
var (
	welcomeLook    = []string{"Mode", "Accent colour", "Take the colour from the playing cover"}
	welcomeChoices = []string{"Search and stream from YouTube Music", "Check for updates by itself", "Open when Windows starts", "Keep playing in the tray"}
)

func (a *App) openWelcome() {
	a.intro = welcomeState{open: true, way: 1}
}

func (a *App) finishWelcome() {
	then := a.intro.importAfter
	a.intro = welcomeState{}
	st := a.lib.Settings()
	if !st.Welcomed {
		st.Welcomed = true
		a.lib.SetSettings(st)
		a.save()
	}
	if then {
		a.openImport()
	}
}

// welcomeStep turns a page; past the last one the welcome is done.
func (a *App) welcomeStep(by int) {
	n := a.intro.page + by
	switch {
	case n >= len(welcomePages):
		a.finishWelcome()
	case n >= 0:
		a.intro.page, a.intro.way = n, float32(by)
	}
}

// pickSettings are the named settings, in the order asked for.
func pickSettings(tabs []settingsTab, titles []string) []setting {
	var out []setting
	for _, title := range titles {
		for _, tab := range tabs {
			if i := slices.IndexFunc(tab.items, func(item setting) bool { return item.title == title }); i >= 0 {
				item := tab.items[i]
				item.group = ""
				out = append(out, item)
				break
			}
		}
	}
	return out
}

func (a *App) welcomeView(c *ui.Context, s theme.Scheme) {
	// A question asked over the welcome has the keys.
	if !a.prompt.open {
		switch {
		case c.Shortcut(0, ui.KeyRight):
			a.welcomeStep(1)
		case c.Shortcut(0, ui.KeyLeft):
			a.welcomeStep(-1)
		case c.Shortcut(0, ui.KeyEscape):
			if a.intro.page == 0 {
				a.finishWelcome()
			} else {
				a.welcomeStep(-1)
			}
		}
	}
	if !a.intro.open {
		return
	}
	page := a.intro.page
	screen := ui.Column(c.Key("welcome")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(s.Background).AlignItems(ui.Stretch)
	screen.Draw(func(p *ui.Painter, r ui.Rect) { paintAurora(p, r, r, 0, s, true) })
	screen.Children(func() {
		bar := c.TitleBar()
		ui.Row(c.Key("welcome-top")).Height(56).Shrink(0).Padding(0, max(bar.Right, 0)+12, 0, 16).Gap(8).AlignItems(ui.Center).DragWindow().Children(func() {
			if page > 0 && button(c, "welcome-back", "Back", icons.CaretLeft, ui.Transparent, s.OnSurface).Clicked() {
				a.welcomeStep(-1)
			}
			ui.Box(c).Grow(1)
			if page < len(welcomePages)-1 && button(c, "welcome-skip", "Skip", nil, ui.Transparent, s.OnSurfaceVariant).Clicked() {
				a.finishWelcome()
			}
		})
		ui.Scroll(c.Key("welcome-scroll-" + welcomePages[page])).Grow(1).MinHeight(0).Children(func() {
			change := ui.ElementTransition{Duration: 340 * time.Millisecond, Ease: arrive, ExitDuration: -1, Enter: &ui.Motion{X: a.intro.way * 40}}
			if a.still(c) {
				change.Duration = -1
			}
			ui.Column(c.Key("welcome-page-" + welcomePages[page])).AlignItems(ui.Center).PaddingX(24).PaddingY(8).Transition(change).Children(func() {
				ui.Column(c).Width(520).MaxWidth(520).Gap(14).Children(func() { a.welcomePage(c, s, welcomePages[page]) })
			})
		})
		ui.Column(c.Key("welcome-foot")).Shrink(0).Gap(14).Padding(10, 24, 24, 24).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(5).Label("Page " + itoa(page+1) + " of " + itoa(len(welcomePages))).Children(func() {
				for i := range welcomePages {
					dot := ui.Box(c.Key("dot-" + itoa(i))).Height(6).Width(6).Radius(3).Background(s.OutlineVariant)
					if i == page {
						dot.Width(18).Background(s.Primary)
					}
				}
			})
			label := "Next"
			switch page {
			case 0:
				label = "Set it up"
			case len(welcomePages) - 1:
				label = "Start listening"
			}
			if button(c, "welcome-next", label, nil, s.Primary, s.OnPrimary).Height(48).Width(320).Clicked() {
				a.welcomeStep(1)
			}
		})
	})
}

func welcomeTitle(c *ui.Context, s theme.Scheme, title, note string) {
	ui.Column(c).Gap(4).AlignItems(ui.Center).Padding(0, 0, 6, 0).Children(func() {
		text(c, title, 26, 800, s.OnSurface).TextAlign(ui.Center)
		if note != "" {
			text(c, note, 13.5, 500, s.OnSurfaceVariant).TextAlign(ui.Center)
		}
	})
}

func (a *App) welcomePage(c *ui.Context, s theme.Scheme, name string) {
	switch name {
	case "hello":
		moving := !a.still(c)
		ui.Column(c.Key("hello")).AlignItems(ui.Center).Gap(10).Padding(72, 0, 0, 0).Children(func() {
			ui.Box(c.Key("hello-mark")).Size(148, 148).Label("MuseFlow").Draw(func(p *ui.Painter, r ui.Rect) {
				passed := helloWait + helloFill + helloGlow
				if moving {
					if a.intro.since.IsZero() {
						a.intro.since = p.Now()
					}
					passed = p.Now().Sub(a.intro.since)
				}
				drawHello(p, r, s.OnSurface.Alpha(0.12), passed)
			})
			text(c, "MuseFlow", 46, 800, s.OnSurface).Margin(12, 0, 0, 0)
			text(c, "Music without the noise.", 17, 700, s.OnSurface)
			text(c, "No ads. No payments. Just the songs you love.", 14, 500, s.OnSurfaceVariant)
		})
	case "music":
		a.welcomeMusic(c, s)
	case "look":
		welcomeTitle(c, s, "Make it yours", "Pick how MuseFlow looks.")
		settingsGroups(c, s, "welcome-", pickSettings(a.settingsTabs(c, s), welcomeLook))
	case "choices":
		welcomeTitle(c, s, "A few choices", "Change any of these later in Settings.")
		settingsGroups(c, s, "welcome-", pickSettings(a.settingsTabs(c, s), welcomeChoices))
	case "maker":
		welcomeTitle(c, s, "Who makes MuseFlow", "")
		a.maker(c, s)
	}
}

// welcomeMusic is the ways to bring music in; the first is for someone coming
// from the phone app.
func (a *App) welcomeMusic(c *ui.Context, s theme.Scheme) {
	welcomeTitle(c, s, "Bring your music", "Start with the songs you already love.")
	if choiceRow(c, s, "welcome-restore", icons.ArrowClockwise, "Restore a backup from your phone",
		"Likes, playlists and history from the MuseFlow phone app.", icons.CaretRight, s.OnSurfaceVariant) {
		a.chooseFile()
	}
	if a.canSignIn() {
		switch {
		case a.account.signed:
			choiceRow(c, s, "welcome-account", icons.UserCircle, "YouTube Music connected",
				cmp.Or(a.account.who.Name, "Your music is being brought in."), icons.CheckCircleFill, s.Primary)
		case a.account.waiting:
			if choiceRow(c, s, "welcome-account", icons.UserCircle, "Waiting for you to sign in",
				"Sign in to Google in the window that opened. Click here to cancel.", icons.X, s.OnSurfaceVariant) {
				a.cancelSignIn()
			}
		default:
			note := "A separate window opens for your likes and playlists. MuseFlow never sees your password."
			if a.account.problem != "" {
				note = capitalised(a.account.problem)
			}
			if choiceRow(c, s, "welcome-account", icons.UserCircle, "Sign in to YouTube Music", note, icons.CaretRight, s.OnSurfaceVariant) {
				a.signIn()
			}
		}
	}
	folders := len(a.lib.Folders())
	note, end, ink := "Play the songs already on this PC.", icons.CaretRight, s.OnSurfaceVariant
	if folders > 0 {
		note, end, ink = count(folders, "folder", "folders")+" added. Click to add another.", icons.CheckCircleFill, s.Primary
	}
	if choiceRow(c, s, "welcome-folder", icons.FolderPlus, "Add your music folder", note, end, ink) {
		a.addFolder()
	}
	note, end, ink = "Bring songs and playlists from Spotify, YouTube Music or a file.", icons.CaretRight, s.OnSurfaceVariant
	if a.intro.importAfter {
		note, end, ink = "It opens when you finish here.", icons.CheckCircleFill, s.Primary
	}
	if choiceRow(c, s, "welcome-import", icons.Download, "Import from Spotify or a playlist", note, end, ink) {
		a.intro.importAfter = !a.intro.importAfter
	}
	text(c, "All optional. You can do any of this later in Settings.", 12.5, 500, s.OnSurfaceVariant).TextAlign(ui.Center)
}
