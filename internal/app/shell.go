package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/assets"
	"museflow/internal/icons"
	"museflow/internal/theme"
)

const (
	railWidth    = 92
	pagePad      = 28
	playerHeight = 96
)

var mark = ui.MustParseSVG(assets.MarkSVG)

func itoa(n int) string { return strconv.Itoa(n) }

// view builds the window for every frame.
// screen is the whole window.
func (a *App) screen(c *ui.Context) {
	a.drawZoom(c)
	s := a.applyTheme(c)
	// Keys belong to a dialog while one is open.
	if !a.dialogOpen() && !a.replay.open {
		if a.rebinding != "" {
			a.captureKeys(c)
		} else {
			a.shortcuts(c)
			a.zoomShortcuts(c)
		}
	}

	// Under the full player, Replay or ambient mode nothing of the page shows.
	hidden := a.now.open && a.now.risen && !a.now.closing || a.replay.open || a.fx.ambient
	root := ui.Row(c).Fill().Background(s.Background).AlignItems(ui.Stretch)
	a.dropZone(c, s, root)
	root.Children(func() {
		a.rail(c, s)
		ui.Column(c).Grow(1).MinWidth(0).Padding(0, 8, 8, 0).Children(func() {
			// The window's buttons have a strip of their own above the sheet:
			// across its corner they looked like a frame gone wrong.
			ui.Box(c.Key("title-strip")).Height(titleStrip(c)).Shrink(0).DragWindow()
			sheet := ui.Column(c.Key("sheet")).Grow(1).MinHeight(0).Radius(theme.RadiusXXL).Background(s.Surface).Clip()
			a.aurora(sheet, s, a.lib.Settings().Look.Palette == "glow")
			sheet.Children(func() {
				if !hidden {
					a.stage(c, func() { a.pageView(c, s) })
				}
			})
		})
	})
	if a.current != 0 && !hidden {
		a.playerBar(c, s)
	}
	if a.now.open {
		a.nowPlaying(c, s)
	}
	if a.replay.open {
		a.replayView(c, s)
	}
	if a.fx.ambient {
		a.ambientView(c, s)
	}
	a.keepScreenOn(a.fx.ambient && a.player.Playing())
	if a.intro.open {
		a.welcomeView(c, s)
	}
	a.dialogs(c, s)
	a.toast(c, s)
	a.guardWindowButtons(c)
}

func (a *App) pageView(c *ui.Context, s theme.Scheme) {
	switch a.page {
	case pageHome:
		a.home(c, s)
	case pageSearch:
		a.searchPage(c, s)
	case pageLibrary:
		a.libraryPage(c, s)
	case pageSettings:
		a.settingsPage(c, s)
	case pageWeb:
		a.webView(c, s)
	case pageCharts:
		a.chartsView(c, s)
	case pageDrops:
		a.dropsView(c, s)
	case pageStats:
		a.statsView(c, s)
	case pageImport:
		a.importView(c, s)
	}
}

// aurora washes the top of the sheet with the theme's own light; the
// gradient palette lets it reach further.
func (a *App) aurora(el ui.Element, s theme.Scheme, glow bool) {
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		a.sheet = r
		paintAurora(p, r, r, theme.RadiusXXL, s, glow)
	})
}

// paintAurora paints into a rectangle that light as it lies over the sheet. A
// bar pinned over a list paints its own part of it, to stay the same colour as
// the page around it. Only the rectangle asked for is painted: a larger one
// trimmed to it leaves a dark patch while the page is moving.
func paintAurora(p *ui.Painter, sheet, into ui.Rect, round float32, s theme.Scheme, glow bool) {
	if into.W <= 0 || into.H <= 0 {
		return
	}
	strength, reach := float32(0.22), float32(1)
	if !s.Dark {
		strength = 0.14
	}
	if glow {
		strength, reach = strength*2, 1.7
	}
	for _, blob := range []struct {
		x, y, radius, alpha float32
		color               ui.Color
	}{
		{0.12, -0.05, 520, strength, s.Primary},
		{0.62, -0.12, 460, strength * 0.7, s.Tertiary},
	} {
		// The centre is given as a part of the rectangle painted.
		centre := ui.Point{X: (sheet.X + blob.x*sheet.W - into.X) / into.W, Y: (sheet.Y + blob.y*sheet.H - into.Y) / into.H}
		p.FillRadialGradient(into, ui.RadialGradient{
			Center: centre, Radius: blob.radius * reach, Oklab: true,
			Stops: []ui.GradientStop{
				{Color: blob.color.Alpha(blob.alpha), At: 0},
				{Color: blob.color.Alpha(blob.alpha * 0.4), At: 0.5},
				{Color: blob.color.Alpha(0), At: 1},
			},
		}, round)
	}
}

// rail is the Android bottom bar stood on its side: the same four places,
// the same icons and the same pill behind the chosen one.
func (a *App) rail(c *ui.Context, s theme.Scheme) {
	// Window buttons on the left lie over the rail's top.
	top := float32(14)
	if bar := c.TitleBar(); bar.Left > 0 {
		top = bar.Height
	}
	ui.Column(c.Key("rail")).Width(railWidth).Shrink(0).AlignItems(ui.Center).Gap(6).Padding(top, 0, 16, 0).Children(func() {
		ui.Box(c).Size(44, 44).Center().DragWindow().Children(func() {
			ui.Image(c, mark).Size(34, 34).Label("MuseFlow")
		})
		ui.Box(c).Height(18)
		items := []struct {
			page         page
			label        string
			icon, filled *ui.SVG
		}{
			{pageHome, "Home", icons.NavHomeOutline, icons.NavHomeFilled},
			{pageSearch, "Search", icons.NavSearchOutline, icons.NavSearchFilled},
			{pageLibrary, "Library", icons.NavLibraryOutline, icons.NavLibraryFilled},
		}
		item := func(p page, label string, icon, filled *ui.SVG) {
			selected := a.page == p || a.page > pageSettings && a.cameFrom == p
			b := ui.ButtonBase(c.Key("nav-"+label)).Column().Width(railWidth-14).AlignItems(ui.Center).Gap(5).
				Padding(4, 0, 4, 0).Radius(theme.RadiusLarge).Cursor(ui.CursorPointer).Label(label)
			ink := s.OnSurfaceVariant
			shown := icon
			if selected {
				ink, shown = s.OnPrimaryContainer, filled
			}
			b.Children(func() {
				pill := ui.Box(c).Height(34).Radius(theme.RadiusFull).Center()
				k := pill.Spring("chosen", boolTo(selected), ui.SpringOptions{Bounce: 0.2})
				pill.Width(48 + 16*min(1.1, max(0, k)))
				fill := s.PrimaryContainer.Alpha(min(1, max(0, k)))
				if !selected && (b.Hovered() || b.FocusVisible()) {
					fill = s.OnSurface.Alpha(0.09)
				}
				pill.Background(fill)
				pill.Children(func() {
					icon := ui.Box(c.Key(shown)).Center()
					if !a.still(c) {
						icon.Transition(ui.ElementTransition{Animation: &ui.Bouncy, Enter: &ui.Motion{Scale: 0.55}})
					}
					icon.Children(func() { ui.Icon(c, shown).FontSize(22).TextColor(ink) })
				})
				color := s.OnSurfaceVariant
				if selected {
					color = s.OnSurface
				}
				line(c, label, 11.5, 700, color)
			})
			if b.Clicked() {
				a.navigate(p)
			}
		}
		for _, it := range items {
			item(it.page, it.label, it.icon, it.filled)
		}
		ui.Spacer(c)
		// Never forgotten by accident: it says so wherever you are.
		if a.lib.Settings().Private {
			off := ui.ButtonBase(c.Key("private-off")).Column().Width(railWidth-14).AlignItems(ui.Center).Gap(3).Padding(8, 0, 8, 0).
				Radius(theme.RadiusLarge).Cursor(ui.CursorPointer).Label("Private session is on; end it").
				Tooltip("What you play is not being remembered. Press to end the private session.").Background(s.PrimaryContainer)
			off.Children(func() {
				ui.Icon(c, icons.MoonStars).FontSize(20).TextColor(s.OnPrimaryContainer)
				line(c, "Private", 11.5, 800, s.OnPrimaryContainer)
			})
			if off.Clicked() {
				a.setPrivate(false)
			}
		}
		ui.Column(c.Key("rail-end")).Height(playerHeight).Center().Children(func() {
			item(pageSettings, "Settings", icons.NavSettingsOutline, icons.NavSettingsFilled)
		})
	})
}

// sheetMargin is the gap round the page's sheet.
const sheetMargin = 8

// titleStrip is the room above the sheet: the window buttons' height where
// there are any, and otherwise the sheet's margin, as in full screen. Some Linux desktops
// are set to put the buttons on the left.
func titleStrip(c *ui.Context) float32 {
	if bar := c.TitleBar(); bar.Right > 0 || bar.Left > 0 {
		return max(sheetMargin, bar.Height)
	}
	return sheetMargin
}

// header is the top row of a page: its title, which also moves the window,
// then the page's own buttons clear of the window controls.
func (a *App) header(c *ui.Context, s theme.Scheme, title string, actions func()) {
	// What the strip above takes is taken out of the header, so that the page
	// does not move down. No more than its own top padding, though: a Linux
	// desktop's buttons are taller, and the title would be crowded.
	lift := min(titleStrip(c)-sheetMargin, 24)
	ui.Row(c.Key("header")).Height(90-lift).Shrink(0).Padding(max(8, 24-lift), pagePad, 0, pagePad).
		Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
		line(c, title, 30, 800, s.OnSurface).LetterSpacing(-0.5).Grow(1)
		if a.scanning != "" {
			line(c, a.scanning, 12.5, 600, s.OnSurfaceVariant)
		}
		if actions != nil {
			actions()
		}
	})
}

// clearance keeps the last row above the floating player.
func (a *App) clearance() float32 {
	if a.current == 0 {
		return 28
	}
	return playerHeight + 24
}

func (a *App) toast(c *ui.Context, s theme.Scheme) {
	// The row stays, so that a message can leave as well as arrive.
	ui.Row(c.Key("toast")).Absolute().Left(railWidth).Right(0).Bottom(a.clearance() + 4).Justify(ui.Center).PassThrough().Children(func() {
		if a.message == "" {
			return
		}
		pill := ui.Box(c.Key(a.message)).Radius(theme.RadiusFull).Padding(10, 18, 10, 18).Background(s.OnSurface).
			Shadow(0, 8, 24, 0, black.Alpha(0.4)).PassThrough()
		if !a.still(c) {
			pill.Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Y: 24, Scale: 0.94}, Exit: &ui.Motion{Y: 16}, ExitDuration: 160 * time.Millisecond})
		}
		pill.Children(func() {
			text(c, a.message, 13, 600, s.Surface)
		})
	})
}

func (a *App) shortcuts(c *ui.Context) {
	if a.now.open && c.Shortcut(0, ui.KeyF11) {
		a.toggleFullScreen()
	}
	if c.Shortcut(0, ui.KeyEscape) {
		switch {
		// What is on top is left first. Ambient mode is handled here because
		// this runs before it is drawn and would otherwise take the key.
		case a.fx.ambient:
			a.fx.ambient = false
		case a.fx.fullScreen:
			a.toggleFullScreen()
		case a.now.open:
			a.now.closing = true
		case a.page == pageWeb:
			a.back()
		case a.page > pageSettings:
			a.navigate(a.cameFrom)
		case a.filter != nil:
			a.filter = nil
		}
	}
	a.boundShortcuts(c)
}
