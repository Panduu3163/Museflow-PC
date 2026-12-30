package app

import (
	"github.com/egoist/mygo/ui"

	"museflow/internal/theme"
)

// Menus are drawn inside the window in the app's own look, as Echo Music's
// are, not as Windows draws its menus.

type menuThemeKey struct {
	base *ui.Theme
}

// stroked is a small icon drawn as a line, for what the icon set has none of.
func stroked(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

var (
	iconPlayNext = stroked(`<path d="M4 6h11M4 12h7M4 18h7"/><path d="M15 12l6 4-6 4z"/>`)
	iconDislike  = stroked(`<path d="M17 14V3H6.5a2 2 0 0 0-2 1.6l-1.4 7A2 2 0 0 0 5 14h5l-1 4.5a2 2 0 0 0 2 2.5l4-7zM17 3h3.5v11H17"/>`)
	iconCopy     = stroked(`<rect x="8.5" y="8.5" width="12" height="12" rx="2.5"/><path d="M15.5 8.5V6A2.5 2.5 0 0 0 13 3.500H6A2.500 2.500 0 0 0 3.500 6v7A2.500 2.500 0 0 0 6 15.500h2.500"/>`)
	iconDetails  = stroked(`<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>`)
	iconRadio    = stroked(`<circle cx="12" cy="12" r="2"/><path d="M8 8a5.6 5.6 0 0 0 0 8M16 8a5.600 5.600 0 0 1 0 8M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14"/>`)
	iconWindow   = stroked(`<path d="M3 5.500h18v13H3z"/><path d="M12 12h6.500v4H12z"/>`)
	iconUp       = stroked(`<path d="M6 14.500l6-6 6 6"/>`)
	iconDown     = stroked(`<path d="M6 9.500l6 6 6-6"/>`)
	iconShare    = stroked(`<circle cx="6" cy="12" r="2.6"/><circle cx="17.5" cy="5.5" r="2.6"/><circle cx="17.5" cy="18.5" r="2.6"/><path d="M8.3 10.7l6.9-3.9M8.3 13.3l6.9 3.9"/>`)
	iconEdit     = stroked(`<path d="M4 20l1-4L16 5a2.1 2.1 0 0 1 3 3L8 19z"/><path d="M14 7l3 3"/>`)
)

// menuTheme is the app's colours as its menus use them: a raised panel, and a
// soft shade under the pointer in place of a solid one.
func (a *App) menuTheme(c *ui.Context, s theme.Scheme) *ui.Theme {
	base := c.Theme()
	if a.menuLooks == nil {
		a.menuLooks = map[menuThemeKey]*ui.Theme{}
	}
	key := menuThemeKey{base}
	if t := a.menuLooks[key]; t != nil {
		return t
	}
	t := *base
	t.Background = s.SurfaceHigh
	t.Border = s.OutlineVariant.Alpha(0.55)
	t.Accent = s.SurfaceHigh.Mix(s.OnSurface, 0.10)
	t.AccentText = s.OnSurface
	t.SurfaceHover = t.Accent
	t.Text, t.TextMuted = s.OnSurface, s.OnSurfaceVariant
	t.Radius = 9
	t.FontSize = 13.5
	if len(a.menuLooks) > 8 {
		clear(a.menuLooks)
	}
	a.menuLooks[key] = &t
	return &t
}

func menuPanel(panel ui.Element) {
	panel.MinWidth(232).Padding(6).Radius(16).NoShadow().Shadow(0, 16, 44, 0, black.Alpha(0.42))
}

func menuItem(item ui.Element) {
	item.MinHeight(38).Padding(8, 12).Radius(10).FontWeight(600)
}

// withMenuTheme builds what draw builds in the menus' colours.
func (a *App) withMenuTheme(c *ui.Context, draw func()) {
	before := c.Theme()
	s, _ := a.themeFor(before.Dark)
	c.SetTheme(a.menuTheme(c, s))
	draw()
	c.SetTheme(before)
}

// dropMenu makes el a button that opens the menu build fills.
func (a *App) dropMenu(c *ui.Context, el ui.Element, build func(*ui.Menu)) ui.Element {
	a.withMenuTheme(c, func() {
		el.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{Panel: menuPanel, Item: menuItem})
	})
	return el
}

// rightMenu gives el the menu build fills, for the secondary button.
func (a *App) rightMenu(c *ui.Context, el ui.Element, build func(*ui.Menu)) ui.Element {
	a.withMenuTheme(c, func() {
		el.PopoverMenu(build, ui.PopoverMenuOptions{Panel: menuPanel, Item: menuItem})
	})
	return el
}

// menuLine is an item's icon and words.
func menuLine(icon *ui.SVG, label string) func(ui.MenuItemContent) {
	return func(item ui.MenuItemContent) {
		c, ink, muted := item.Context, item.Text, item.Muted
		if item.Disabled {
			ink, muted = ink.Alpha(0.4), muted.Alpha(0.4)
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).FontSize(17).TextColor(muted)
			line(c, label, 13.5, 600, ink)
		})
	}
}

// menuEntry is a menu item with its icon.
func menuEntry(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return m.Item(label).Content(menuLine(icon, label))
}

// submenu is menuEntry for an item that opens a menu of its own.
func submenu(m *ui.Menu, icon *ui.SVG, label string, build func(*ui.Menu)) *ui.MenuItem {
	return m.Submenu(label, build).Content(menuLine(icon, label))
}
