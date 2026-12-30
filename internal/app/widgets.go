package app

import (
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"museflow/internal/artwork"
	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

const (
	fontUI     = "Plus Jakarta Sans"
	fontPoster = "Anton"
)

// Tile colours of the Android library screen.
var (
	tileLiked = ui.Hex("#e84a2a")
	tileLocal = ui.Hex("#ffd34d")
	tileInk   = ui.Hex("#231a00")
	white     = ui.RGB(255, 255, 255)
	black     = ui.RGB(0, 0, 0)
)

// accents are the colours offered for the app; the first is Android's own.
var accents = []struct{ hex, name string }{
	{"", "Aurora violet"}, {"#3b6fe0", "Ocean"}, {"#0f9d8a", "Lagoon"}, {"#4f9a3f", "Leaf"},
	{"#d9a400", "Amber"}, {"#e84a2a", "Ember"}, {"#c2377e", "Rose"},
}

type themeKey struct {
	dark, black, mono bool
	palette           string
	seed              ui.Color
}

// isDark says whether the app is drawn dark: as chosen, or as Windows is.
func (a *App) isDark() bool {
	st := a.lib.Settings()
	if st.Look.System {
		return a.systemDark
	}
	return !st.Light
}

// themeFor is the colours the look asks for.
func (a *App) themeFor(dark bool) (theme.Scheme, themeKey) {
	look := a.lib.Settings().Look
	key := themeKey{dark: dark, black: look.Black && dark, mono: look.Mono, palette: look.Palette, seed: theme.Seed}
	if look.Accent != "" {
		key.seed = ui.Hex(look.Accent)
	}
	if look.FromCover {
		if t, ok := a.track(a.current); ok {
			key.seed = a.tint(t, key.seed)
		}
	}
	s, ok := a.themeCache[key]
	if !ok {
		seed := key.seed
		if key.mono {
			seed = ui.Hex("#808080")
		}
		s = theme.Styled(seed, dark, key.palette)
		if key.black {
			s = theme.PureBlack(s)
		}
		if len(a.themeCache) > 64 {
			clear(a.themeCache)
		}
		a.themeCache[key] = s
	}
	return s, key
}

func (a *App) scheme(c *ui.Context) theme.Scheme {
	s, _ := a.themeFor(a.isDark())
	return s
}

// darkScheme is for the screens that are dark in either theme.
func (a *App) darkScheme() theme.Scheme {
	s, _ := a.themeFor(true)
	return s
}

// applyTheme gives MyGo's own controls the app's colours.
func (a *App) applyTheme(c *ui.Context) theme.Scheme {
	s, key := a.themeFor(a.isDark())
	if a.uiTheme == nil || a.uiThemeKey != key {
		u := *c.Theme()
		u.Dark = s.Dark
		u.Background = s.Background
		u.Surface = s.SurfaceHigh
		u.SurfaceHover = s.SurfaceHigh.Mix(s.OnSurface, 0.08)
		u.SurfacePressed = s.SurfaceHigh.Mix(s.OnSurface, 0.12)
		u.Border = s.OutlineVariant
		u.Text = s.OnSurface
		u.TextMuted = s.OnSurfaceVariant
		u.Accent = s.Primary
		u.AccentText = s.OnPrimary
		u.Selection = s.Primary.Alpha(0.32)
		u.Focus = s.Primary
		u.Radius = theme.RadiusMedium
		u.Font = fontUI
		u.FontSize = 14
		a.uiTheme, a.uiThemeKey = &u, key
	}
	c.SetTheme(a.uiTheme)
	// The menus of text boxes too.
	c.SetMenuPresentation(ui.PopoverMenus)
	return s
}

func text(c *ui.Context, s string, size float32, weight int, color ui.Color) ui.Element {
	return ui.Text(c, s).FontSize(size).FontWeight(weight).TextColor(color)
}

func line(c *ui.Context, s string, size float32, weight int, color ui.Color) ui.Element {
	return text(c, s, size, weight, color).SingleLine()
}

func poster(c *ui.Context, s string, size float32, color ui.Color) ui.Element {
	return ui.Text(c, strings.ToUpper(s)).Font(fontPoster).FontSize(size).TextColor(color).SingleLine()
}

// state is the wash a control shows under the pointer and the keyboard.
func state(el ui.Element, base, on ui.Color) ui.Color {
	switch {
	case el.Pressed():
		return base.Mix(on, 0.14)
	case el.Hovered() || el.FocusVisible():
		if base.A == 0 {
			return on.Alpha(0.09)
		}
		return base.Mix(on, 0.09)
	}
	return base
}

// dialog gives MyGo's own dialog panel the app's shape, so that what is
// inside does not need a second box.
func dialog(panel ui.Element, s theme.Scheme) {
	panel.Background(s.SurfaceHigh).Radius(theme.RadiusXL).Padding(0)
}

// iconButton is a round button holding one icon.
func iconButton(c *ui.Context, key, label string, icon *ui.SVG, size float32, color ui.Color, fill ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(theme.RadiusFull).Center().Shrink(0).
		Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	b.Background(state(b, fill, color))
	pressed(b, 0.88)
	b.Children(func() { glyph(c, icon, size*0.52, color) })
	return b
}

// button is a pill with an optional icon.
func button(c *ui.Context, key, label string, icon *ui.SVG, fill, ink ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Row().Height(40).PaddingX(18).Gap(8).Radius(theme.RadiusFull).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Label(label).Shrink(0)
	b.Background(state(b, fill, ink))
	pressed(b, 0.95)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(17).TextColor(ink)
		}
		line(c, label, 13.5, 700, ink)
	})
	return b
}

// chip is a filter pill that fills with the primary container when chosen.
func chip(c *ui.Context, s theme.Scheme, key, label string, selected bool) bool {
	return pill(c, s, key, label, selected, 36, 18)
}

// smallChip is a chip for rows that hold many choices.
func smallChip(c *ui.Context, s theme.Scheme, key, label string, selected bool) bool {
	return pill(c, s, key, label, selected, 32, 12)
}

func pill(c *ui.Context, s theme.Scheme, key, label string, selected bool, height, padding float32) bool {
	b := ui.ButtonBase(c.Key(key)).Height(height).PaddingX(padding).Radius(theme.RadiusFull).Center().
		Cursor(ui.CursorPointer).Label(label).Shrink(0)
	fill, ink := s.SurfaceHigh, s.OnSurface
	if selected {
		fill, ink = s.PrimaryContainer, s.OnPrimaryContainer
	}
	b.Background(b.AnimateColor("fill", state(b, fill, ink), ui.Animation{Duration: 160 * time.Millisecond}))
	pressed(b, 0.95)
	b.Children(func() { line(c, label, 13, 700, ink) })
	return b.Clicked()
}

func hashed(text string) float64 {
	h := uint32(2166136261)
	for i := 0; i < len(text); i++ {
		h = (h ^ uint32(text[i])) * 16777619
	}
	return float64(h%360) / 360
}

// placeholder is the colourful tile shown when a track has no cover, so that
// every card still looks like a record.
func placeholder(seed string) (ui.Color, ui.Color) {
	hues := []string{"#7c5cff", "#e84a2a", "#f59e0b", "#0f9d8a", "#c2377e", "#3b6fe0", "#7a9a2a", "#a4540c"}
	base := ui.Hex(hues[int(hashed(seed)*float64(len(hues)))%len(hues)])
	return base, base.Mix(black, 0.55)
}

// still is YouTube's own picture of a video, which every video has.
func still(video string) string {
	if len(video) != 11 {
		return ""
	}
	return "https://i.ytimg.com/vi/" + video + "/mqdefault.jpg"
}

// standIn is the size of the pictures shown while a sharper one loads.
const standIn = 320

var (
	googleSize = regexp.MustCompile(`=w\d+-h\d+`)
	videoStill = regexp.MustCompile(`^https://i\.ytimg\.com/vi(?:_webp)?/([\w-]{11})/`)
)

// sharper is the address of a picture large enough for a big cover. Songs
// arrive with addresses of small pictures: the same servers hand out larger
// ones when asked.
func sharper(address string, pixels int) string {
	if pixels <= 400 {
		return address
	}
	if m := videoStill.FindStringSubmatch(address); m != nil {
		return "https://i.ytimg.com/vi/" + m[1] + "/maxresdefault.jpg"
	}
	if strings.Contains(address, ".googleusercontent.com/") {
		return googleSize.ReplaceAllString(address, "=w1200-h1200")
	}
	return address
}

// artOf is where a song's cover comes from.
func artOf(t library.Track) (string, int64) {
	if t.Video != "" && t.Art != "" {
		return t.Art, 0
	}
	if t.Video != "" {
		return still(t.Video), 0
	}
	return t.Path, t.Modified
}

func (a *App) picture(t library.Track, pixels int) *artwork.Picture {
	path, stamp := artOf(t)
	if a.art == nil || path == "" {
		return nil
	}
	if larger := sharper(path, pixels); larger != path && !a.art.Failed(larger, stamp, pixels) {
		if p := a.art.Get(larger, stamp, pixels); p != nil {
			return p
		}
		// The smaller one stands in while the sharp one is on its way.
		if p := a.art.Get(path, stamp, standIn); p != nil {
			return p
		}
		return nil
	}
	if p := a.art.Get(path, stamp, pixels); p != nil {
		return p
	}
	// A copy of another size already in memory is better than a blank while
	// loading.
	if p := a.anySize(path, stamp); p != nil {
		return p
	}
	// An address brought from elsewhere may no longer answer.
	if t.Video != "" && a.art.Failed(path, stamp, pixels) {
		if other := still(t.Video); other != "" && other != path {
			return a.art.Get(other, 0, pixels)
		}
	}
	return nil
}

// The sizes pictures are asked in, the sharpest first.
var pictureSizes = []int{800, 640, standIn, 128, 96}

func (a *App) anySize(path string, stamp int64) *artwork.Picture {
	for _, side := range pictureSizes {
		if p := a.art.Ready(path, stamp, side); p != nil {
			return p
		}
	}
	return nil
}

// awaits says a track has a picture that may still come.
func (a *App) awaits(t library.Track, pixels int) bool {
	path, stamp := artOf(t)
	if a.art == nil || path == "" {
		return false
	}
	failed := func(path string, stamp int64) bool {
		return a.art.Failed(path, stamp, pixels) || pixels > standIn && a.art.Failed(path, stamp, standIn)
	}
	if !failed(path, stamp) {
		return true
	}
	other := still(t.Video)
	return other != "" && other != path && !failed(other, 0)
}

// cover draws a track's art in a box of the given size, running overlays on
// top of it. A width of zero fills the parent.
func (a *App) cover(c *ui.Context, t library.Track, width, height, radius float32, pixels int, overlays ...func()) ui.Element {
	box := ui.Box(c).Radius(radius).Clip().Shrink(0)
	if width > 0 {
		box.Size(width, height)
	} else {
		box.Fill()
	}
	// While a picture is on its way the tile is quiet; the bright one with a
	// letter is for songs that have none.
	coming := a.awaits(t, pixels)
	if coming {
		box.Background(ui.Hex("#808080").Alpha(0.16))
	} else {
		from, to := placeholder(t.Album + t.Artist + t.Title)
		box.Gradient(from, to, 145)
	}
	box.Children(func() {
		if !coming {
			first, _ := utf8.DecodeRuneInString(t.Title)
			size := float32(math.Max(14, float64(min(max(width, 40), max(height, 40)))*0.34))
			ui.Box(c).Fill().Center().Children(func() {
				text(c, strings.ToUpper(string(first)), size, 800, white.Alpha(0.85))
			})
		}
		// The picture is painted over the tile. It is asked for only when
		// this is painted, which is when it is on screen: Home builds far
		// more covers than it shows, and loading them all would push the
		// ones in view out of memory, over and over.
		still := a.still(c)
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Draw(func(p *ui.Painter, r ui.Rect) {
			if picture := a.picture(t, pixels); picture != nil {
				p.Clip(r, radius, func() { a.fadeIn(p, picture.Bitmap, r, !still) })
			}
		})
		for _, overlay := range overlays {
			overlay()
		}
	})
	return box
}

// playDot is the round button that appears on a hovered card.
func playDot(c *ui.Context, key string, s theme.Scheme, size float32, shown bool, label string) bool {
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(theme.RadiusFull).Center().Cursor(ui.CursorPointer).Label(label)
	b.Background(state(b, s.Primary, s.OnPrimary))
	target := float32(0)
	if shown || b.FocusVisible() {
		target = 1
	}
	k := min(1, max(0, b.Spring("shown", target, ui.SpringOptions{Duration: 280 * time.Millisecond})))
	b.Opacity(k).Translate(0, 8*(1-k)).Shadow(0, 6, 16, 0, black.Alpha(0.4*k))
	if target == 0 {
		b.PassThrough()
	}
	b.Children(func() { ui.Icon(c, icons.PlayFill).FontSize(size * 0.42).TextColor(s.OnPrimary) })
	return b.Clicked()
}

// card is a cover with two lines below it, used by every shelf.
func (a *App) card(c *ui.Context, s theme.Scheme, key, title, subtitle string, t library.Track, size float32, round bool, menu func(*ui.Menu), over ...func()) (open, play bool) {
	card := ui.ButtonBase(c.Key(key)).Column().Width(size).Shrink(0).Gap(10).Cursor(ui.CursorPointer).Label(title)
	hovered := card.Hovered() || card.FocusWithin()
	lift := card.Spring("lift", boolTo(hovered), ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15})
	pressed(card, 0.97)
	if menu != nil {
		a.rightMenu(c, card, menu)
	}
	radius := theme.RadiusLarge
	if round {
		radius = size / 2
	}
	var cover ui.Element
	card.Children(func() {
		art := a.cover(c, t, size, size, radius, 320, append(over, func() {
			ui.Box(c).Absolute().Right(10).Bottom(10).Children(func() {
				play = playDot(c, "play", s, 44, hovered, "Play "+title)
			})
		})...)
		art.Translate(0, -4*lift).Shadow(0, 8*lift, 22*lift, 0, black.Alpha(0.35*lift))
		cover = art
		ui.Column(c).Gap(2).Width(size).AlignItems(map[bool]ui.Align{true: ui.Center, false: ui.Start}[round]).Children(func() {
			line(c, title, 14, 700, s.OnSurface).MaxWidth(size)
			line(c, subtitle, 12.5, 500, s.OnSurfaceVariant).MaxWidth(size)
		})
	})
	open = card.Clicked() && !play
	// The cover of the card pressed flies to the page it opens.
	if open && !a.still(c) {
		a.fx.fly = key
		cover.Transition(ui.ElementTransition{Animation: &ui.Snappy, Match: flight{key}, Fly: true, ScaleContent: true})
	}
	return open, play
}

func boolTo(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// shelf is a heading with arrows over a row of cards that scrolls sideways.
func (a *App) shelf(c *ui.Context, s theme.Scheme, key, title string, count int, item func(i int)) {
	scroll := a.shelfScroll[key]
	if scroll == nil {
		scroll = &ui.ScrollState{}
		a.shelfScroll[key] = scroll
	}
	// The heading is always there; cards far off only hold their room.
	ui.Column(c.Key("shelf-" + key)).Gap(12).Children(func() {
		ui.Row(c).PaddingX(pagePad).Gap(10).AlignItems(ui.Center).Children(func() {
			line(c, title, 21, 800, s.OnSurface).Grow(1)
			back, on := ends(scroll)
			move := ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}
			if arrow(c, s, "Earlier in "+title, "Earlier in "+title, icons.CaretLeft, 34, back) {
				scroll.ScrollTo(max(0, scroll.X-pageStep(c)), 0, move)
			}
			if arrow(c, s, "Later in "+title, "Later in "+title, icons.CaretRight, 34, on) {
				scroll.ScrollTo(min(scroll.MaxX, scroll.X+pageStep(c)), 0, move)
			}
		})
		a.measured(c, key)
		row := ui.ScrollHorizontal(c.Key("row")).TrackScroll(scroll).Scrollbars(false).Gap(18).
			Padding(6, pagePad, 6, pagePad).AlignItems(ui.Start)
		row.Children(func() {
			for i := range count {
				a.near(c, i, func() { item(i) })
			}
		})
	})
}

// slider is a thin bar with a knob that shows on hover. It returns the value
// shown and whether the user let go of a new one.
func slider(c *ui.Context, s theme.Scheme, key, label string, draft *float64, value, high float64, active *bool, color ui.Color) (float64, bool) {
	if !*active {
		*draft = value
	}
	el := ui.SliderBase(c.Key(key), draft, 0, high).Height(20).PaddingX(7).Label(label)
	released := false
	if el.Changed() {
		*active = true
	}
	if *active && !el.Pressed() {
		*active, released = false, true
	}
	hot := el.Hovered() || el.Pressed() || el.FocusVisible()
	shown := float32(0)
	if high > 0 {
		shown = float32(max(0, min(1, *draft/high)))
	}
	track := s.OnSurface.Alpha(0.16)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		height := float32(4)
		if hot {
			height = 6
		}
		bar := ui.Rect{X: r.X + 7, Y: r.Y + (r.H-height)/2, W: r.W - 14, H: height}
		p.Fill(bar, track, height/2)
		p.Fill(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W * shown, H: height}, color, height/2)
		if hot {
			p.Fill(ui.Rect{X: bar.X + bar.W*shown - 7, Y: r.Y + r.H/2 - 7, W: 14, H: 14}, s.OnSurface, 7)
		}
	})
	return *draft, released
}

func clock(seconds float64) string {
	total := int(max(0, seconds))
	m, sec := total/60, total%60
	two := func(n int) string {
		if n < 10 {
			return "0" + itoa(n)
		}
		return itoa(n)
	}
	if m >= 60 {
		return itoa(m/60) + ":" + two(m%60) + ":" + two(sec)
	}
	return itoa(m) + ":" + two(sec)
}

const fadeTime = 220 * time.Millisecond

// fadeIn paints a cover filling r, cropped to its shape, fading it in the
// first time it is ever painted.
func (a *App) fadeIn(p *ui.Painter, b *ui.Bitmap, r ui.Rect, fade bool) {
	w, h := b.Size()
	if w <= 0 || h <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	// The middle of the picture that has the box's shape.
	src := ui.Rect{W: float32(w), H: float32(h)}
	if src.W/src.H > r.W/r.H {
		cut := src.H * r.W / r.H
		src.X, src.W = (src.W-cut)/2, cut
	} else {
		cut := src.W * r.H / r.W
		src.Y, src.H = (src.H-cut)/2, cut
	}
	var options ui.ImageOptions
	if fade {
		if a.fx.appeared == nil || len(a.fx.appeared) > 600 {
			a.fx.appeared = map[*ui.Bitmap]time.Time{}
		}
		since, seen := a.fx.appeared[b]
		if !seen {
			since = time.Now()
			a.fx.appeared[b] = since
		}
		if age := time.Since(since); age < fadeTime {
			p.AnimationFrame()
			options.Tint = white.Alpha(float32(age) / float32(fadeTime))
			if options.Tint.A == 0 {
				return
			}
		}
	}
	p.ImageRegion(b, src, r, options)
}
