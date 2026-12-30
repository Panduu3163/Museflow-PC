package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// What Windows draws around the app: the window's buttons, its menus, and the
// controls under the taskbar preview.

type chromeState struct {
	theme, buttons mygo.ThemeSource
	thumb          thumbState
	thumbSet       bool
	icons          map[string][]byte
	raised         time.Time // when the pointer last brought the buttons back
}

// thumbState is what the taskbar buttons show.
type thumbState struct {
	song, playing, muted, library bool
}

// raiseWindowButtons puts the minimise, maximise and close buttons back. They
// are a small window of their own over the app's drawing, which MyGo raises and
// paints only when the window changes size. Asking for what the window already
// does lays them out again.
func (a *App) raiseWindowButtons() {
	if a.win != nil && !a.win.IsFullScreen() {
		a.win.SetMaximizable(true)
	}
}

// guardWindowButtons brings the buttons back when the pointer reaches their
// corner and the app still hears it: buttons that are there take the pointer
// themselves.
func (a *App) guardWindowButtons(c *ui.Context) {
	bar := c.TitleBar()
	if bar.Right <= 0 {
		return
	}
	corner := ui.Box(c.Key("window-buttons")).Absolute().Right(0).Top(0).Size(bar.Right, bar.Bottom)
	if _, _, over := corner.PointerPosition(); over && time.Since(a.chrome.raised) > time.Second {
		a.chrome.raised = time.Now()
		a.spawn(func() { a.update(a.raiseWindowButtons) })
	}
}

// themes says which appearance the window's frame should take. Left to
// itself it follows Windows, which puts dark buttons on a black app.
func (a *App) themes() (app, buttons mygo.ThemeSource) {
	app = mygo.ThemeDark
	st := a.lib.Settings()
	switch {
	case st.Look.System:
		app = mygo.ThemeSystem
	case st.Light:
		app = mygo.ThemeLight
	}
	// Replay and ambient mode are dark in either theme.
	buttons = mygo.ThemeSystem
	if a.replay.open || a.fx.ambient {
		buttons = mygo.ThemeDark
	}
	return app, buttons
}

type thumbButton struct {
	icon, tip string
	disabled  bool
	press     func()
}

// thumbButtons are previous, play or pause, next and mute. Their number and
// order stay the same; only what they show changes.
func (a *App) thumbButtons(s thumbState) []thumbButton {
	play, playTip := "play", "Play"
	if s.playing {
		play, playTip = "pause", "Pause"
	}
	sound, soundTip := "sound", "Mute"
	if s.muted {
		sound, soundTip = "muted", "Unmute"
	}
	return []thumbButton{
		{"previous", "Previous", !s.song, a.previous},
		{play, playTip, !s.song && !s.library, a.toggle},
		{"next", "Next", !s.song, func() { a.next(false) }},
		{sound, soundTip, false, a.toggleMute},
	}
}

func (a *App) thumbNow() thumbState {
	return thumbState{song: a.current != 0, playing: a.player.Playing() || a.loading != 0,
		muted: a.muted || a.volume == 0, library: len(a.lists.all) > 0}
}

// syncChrome brings the window frame and the taskbar buttons up to date. It
// runs on the UI thread.
func (a *App) syncChrome() {
	if a.win == nil {
		return
	}
	app, buttons := a.themes()
	if app != a.chrome.theme {
		a.chrome.theme = app
		mygo.Theme.SetSource(app)
	}
	// Followed here, so that the app changes with Windows while it runs.
	if app == mygo.ThemeSystem {
		if dark := mygo.Theme.IsDark(); dark != a.systemDark {
			a.systemDark = dark
			a.redraw()
		}
	}
	if buttons != a.chrome.buttons {
		a.chrome.buttons = buttons
		a.win.SetWindowButtonsTheme(buttons)
	}
	// The buttons under the taskbar preview are a Windows feature.
	if runtime.GOOS != "windows" {
		return
	}
	now := a.thumbNow()
	if a.chrome.thumbSet && now == a.chrome.thumb {
		return
	}
	a.chrome.thumb, a.chrome.thumbSet = now, true
	if a.chrome.icons == nil {
		a.chrome.icons = map[string][]byte{}
	}
	var out []mygo.ThumbButton
	for _, b := range a.thumbButtons(now) {
		icon := a.chrome.icons[b.icon]
		if icon == nil {
			icon = thumbIcon(b.icon)
			a.chrome.icons[b.icon] = icon
		}
		press := b.press
		out = append(out, mygo.ThumbButton{Icon: icon, ToolTip: b.tip, Disabled: b.disabled,
			Click: func(*mygo.ThumbButton, *mygo.Window) {
				press()
				a.syncChrome()
				a.syncMedia()
				a.redraw()
			}})
	}
	if err := a.win.SetThumbBar(out); err != nil {
		log.Printf("taskbar buttons: %v", err)
	}
}

// thumbIcon draws a white sign on a violet disc, which reads on a light
// taskbar and on a dark one.
func thumbIcon(name string) []byte {
	const size, fine = 32, 4
	type point struct{ x, y float64 }
	box := func(x0, y0, x1, y1 float64) []point { return []point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }
	var shapes [][]point
	switch name {
	case "play":
		shapes = [][]point{{{12, 9}, {24, 16}, {12, 23}}}
	case "pause":
		shapes = [][]point{box(10.5, 9.5, 14, 22.5), box(18, 9.5, 21.5, 22.5)}
	case "previous":
		shapes = [][]point{box(9, 10, 11.5, 22), {{23, 10}, {23, 22}, {13, 16}}}
	case "next":
		shapes = [][]point{{{9, 10}, {19, 16}, {9, 22}}, box(20.5, 10, 23, 22)}
	default:
		shapes = [][]point{{{7.5, 13}, {11, 13}, {16, 8.5}, {16, 23.5}, {11, 19}, {7.5, 19}}}
		if name == "muted" {
			// A cross.
			shapes = append(shapes, []point{{19, 13.4}, {20.4, 12}, {26, 17.6}, {24.6, 19}},
				[]point{{24.6, 12}, {26, 13.4}, {20.4, 19}, {19, 17.6}})
		} else {
			// Two waves.
			for _, radius := range []float64{4.2, 8} {
				var arc []point
				for i := range 9 {
					angle := -0.75 + 1.5*float64(i)/8
					arc = append(arc, point{16.5 + (radius+1)*math.Cos(angle), 16 + (radius+1)*math.Sin(angle)})
				}
				for i := 8; i >= 0; i-- {
					angle := -0.75 + 1.5*float64(i)/8
					arc = append(arc, point{16.5 + (radius-1)*math.Cos(angle), 16 + (radius-1)*math.Sin(angle)})
				}
				shapes = append(shapes, arc)
			}
		}
	}
	inside := func(x, y float64) bool {
		for _, shape := range shapes {
			in := false
			for i, j := 0, len(shape)-1; i < len(shape); j, i = i, i+1 {
				a, b := shape[i], shape[j]
				if (a.y > y) != (b.y > y) && x < (b.x-a.x)*(y-a.y)/(b.y-a.y)+a.x {
					in = !in
				}
			}
			if in {
				return true
			}
		}
		return false
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			disc, sign := 0, 0
			for sy := range fine {
				for sx := range fine {
					x, y := float64(px)+(float64(sx)+0.5)/fine, float64(py)+(float64(sy)+0.5)/fine
					if (x-16)*(x-16)+(y-16)*(y-16) <= 15.5*15.5 {
						disc++
						if inside(x, y) {
							sign++
						}
					}
				}
			}
			if disc == 0 {
				continue
			}
			white := float64(sign) / float64(disc)
			mix := func(from uint8) uint8 { return uint8(float64(from) + (255-float64(from))*white) }
			img.SetNRGBA(px, py, color.NRGBA{mix(0x6d), mix(0x4a), mix(0xe8), uint8(255 * disc / (fine * fine))})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return out.Bytes()
}
