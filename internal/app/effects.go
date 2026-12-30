package app

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/backdrop"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// The player's living backgrounds, as the Android app draws them
// (PlayerBackdrop), and the other things that move with the music.

type effects struct {
	// place, depth and step drive page transitions.
	place       string
	depth, step int
	// clock is the backgrounds' own time: it runs only while music does.
	clock float64
	last  time.Time
	mesh  map[string]*liquid
	// energy follows the loudness; ripples are the beats sent out by the halo.
	energy  float64
	ripples []float64
	peaks   map[int][]float32
	// turn is which way the last change of song went; drag is how far the
	// cover has been pulled.
	turn int
	drag float32

	ambient bool
	// stirred is when the mouse last moved over ambient mode, and pointer
	// where; release lets the display sleep again.
	stirred time.Time
	pointer [2]float32
	release func()
	// turned is when Home's large covers last moved on, and featured how
	// often they have.
	turned   time.Time
	featured int
	// view is how the full player is split; fullScreen follows the window.
	view       int
	fullScreen bool
	// lyricRoom is the space left above and below the lyrics.
	lyricRoom float32
	// appeared is when each cover was first painted.
	appeared map[*ui.Bitmap]time.Time
	// spins count the presses of the buttons that turn round.
	spins map[string]int
	// liked is when each song was last liked, for its burst.
	liked map[int]time.Time
	// shownView is the player view last drawn; moved is when the pointer
	// last moved over the player, at pointerX and pointerY.
	shownView          int
	moved              time.Time
	pointerX, pointerY float32
	// cards are the category pictures already decoded.
	cards map[string]*ui.Bitmap
	// loading is when the play button began to wait.
	loading time.Time
	// fly is the card whose cover flies to the page it opens.
	fly string
	// widths is the window width each sideways row was last measured at.
	widths map[string]float32
}

type liquid struct {
	img    *image.RGBA
	bitmap *ui.Bitmap
	key    uint64
}

// backgrounds are the choices, as Android names them.
var backgrounds = []struct{ key, label string }{
	{"", "Album gradient"}, {"solid", "Solid"}, {"blur", "Blurred artwork"}, {"mesh", "Live mesh"},
	{"glow", "Glow animated"}, {"halo", "Pulse halo"}, {"wash", "Apple Music"},
}

func moving(style string) bool {
	return style == "blur" || style == "mesh" || style == "glow" || style == "halo" || style == "wash"
}

// surface is one background to paint.
type surface struct {
	style   string
	tones   [4]backdrop.Lab
	soft    *ui.Bitmap
	dark    bool
	mono    bool
	black   bool
	mini    bool // the floating player's strip
	moving  bool
	radius  float32
	base    ui.Color
	outline ui.Rect // the round cover of the strip, for the halo
	name    string  // keeps a preview's picture apart from the player's
}

func labColor(c backdrop.Lab, alpha float32) ui.Color {
	r, g, b := c.RGB()
	return ui.RGB(r, g, b).Alpha(alpha)
}

// coverTones are the four colours of the current cover, moved to smoothly by
// el when the song changes.
func (a *App) coverTones(c *ui.Context, el ui.Element, t library.Track) (tones [4]backdrop.Lab, soft *ui.Bitmap) {
	var wanted [4]ui.Color
	if picture := a.picture(t, 128); picture != nil {
		wanted, soft = picture.Tones, picture.Soft
	} else {
		base, deep := placeholder(t.Album + t.Artist + t.Title)
		wanted = [4]ui.Color{base, deep, base.Mix(white, 0.3), base.Mix(black, 0.35)}
	}
	glide := ui.Animation{Duration: 900 * time.Millisecond, Oklab: true, NonMotion: true}
	if a.still(c) {
		glide.Duration = time.Millisecond
	}
	for i, w := range wanted {
		now := el.AnimateColor("tone-"+itoa(i), w, glide)
		tones[i] = backdrop.Of(now.R, now.G, now.B)
	}
	return tones, soft
}

// newSurface is a background in the look's settings.
func (a *App) newSurface(c *ui.Context, s theme.Scheme, el ui.Element, t library.Track, style string, mini bool) surface {
	look := a.lib.Settings().Look
	sf := surface{style: style, dark: s.Dark, mono: look.Mono, black: look.Black && s.Dark && !mini, mini: mini,
		moving: a.player.Playing() && !a.still(c), base: s.Background}
	sf.tones, sf.soft = a.coverTones(c, el, t)
	return sf
}

// time moves the backgrounds' clock on while they should move.
func (a *App) advance(move bool) float64 {
	now := time.Now()
	if move && !a.fx.last.IsZero() {
		a.fx.clock += max(0, min(0.1, now.Sub(a.fx.last).Seconds()))
	}
	a.fx.last = now
	return a.fx.clock
}

func (sf surface) fit(i int, low, high, chroma float64) backdrop.Lab {
	if !sf.dark {
		chroma *= 0.6
	}
	return backdrop.Fit(sf.tones[i], low, high, chroma, sf.mono)
}

// tone is a lightness band for the theme: low..high under white text, pale
// under dark text.
func (sf surface) tone(i int, low, high float64) backdrop.Lab {
	if sf.dark {
		return sf.fit(i, low, high, 0.14)
	}
	const floor = backdrop.LightFloor
	return sf.fit(i, floor+(0.56-high)*0.18, floor+0.05+(0.56-low)*0.22, 0.14)
}

func vertical(p *ui.Painter, r ui.Rect, radius float32, stops ...ui.GradientStop) {
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: stops}, radius)
}

func light(p *ui.Painter, r ui.Rect, radius, x, y, reach float32, c backdrop.Lab, strength float32) {
	p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: x, Y: y}, Radius: reach, Oklab: true, Stops: []ui.GradientStop{
		{Color: labColor(c, strength), At: 0}, {Color: labColor(c, strength*0.42), At: 0.55}, {Color: labColor(c, 0), At: 1},
	}}, radius)
}

// paint draws the background over r.
func (a *App) paint(p *ui.Painter, r ui.Rect, sf surface) {
	t := a.advance(sf.moving)
	if sf.moving && moving(sf.style) {
		p.AnimationFrameRate(30)
	}
	sink := func() {
		if sf.black {
			vertical(p, r, sf.radius, ui.GradientStop{Color: black.Alpha(0), At: 0.35}, ui.GradientStop{Color: black, At: 0.95})
		}
	}
	switch sf.style {
	case "solid":
		flat := sf.tone(0, 0.30, 0.38)
		if sf.black {
			flat = sf.tone(0, 0.24, 0.30)
		}
		p.Fill(r, labColor(flat, 1), sf.radius)
		sink()

	case "blur":
		ground := sf.base
		if sf.dark {
			ground = ui.Hex("#151517")
		}
		p.Fill(r, ground, sf.radius)
		if sf.soft != nil {
			zoom := 1.3 + 0.08*math.Sin(t*0.13)
			w, h := r.W*float32(zoom), r.H*float32(zoom)
			shift := ui.Rect{X: r.X - (w-r.W)/2 + r.W*0.08*float32(math.Sin(t*0.11)), Y: r.Y - (h-r.H)/2 + r.H*0.05*float32(math.Cos(t*0.09)), W: w, H: h}
			p.Clip(r, sf.radius, func() { p.Image(sf.soft, shift, ui.FillBox) })
		}
		switch {
		case sf.dark:
			vertical(p, r, sf.radius, ui.GradientStop{Color: black.Alpha(0.34), At: 0},
				ui.GradientStop{Color: black.Alpha(0.48), At: 0.55}, ui.GradientStop{Color: black.Alpha(0.72), At: 1})
		case sf.mini:
			p.Fill(r, sf.base.Alpha(0.74), sf.radius)
		default:
			p.Fill(r, sf.base.Alpha(0.62), sf.radius)
		}
		sink()

	case "mesh", "wash":
		wash := sf.style == "wash" && !sf.mini
		var tones []backdrop.Lab
		pace := 1.8
		if wash {
			pace = 1
			tones = []backdrop.Lab{sf.tone(0, 0.40, 0.48), sf.tone(1, 0.36, 0.46), sf.tone(2, 0.32, 0.42), sf.tone(0, 0.24, 0.32)}
		} else {
			part := func(i int, low, high, pale, chroma float64) backdrop.Lab {
				if sf.dark {
					return sf.fit(i, low, high, chroma)
				}
				return sf.fit(i, pale, pale+0.02, chroma)
			}
			// Bright and deep patches in turn, so the pieces can be told apart.
			tones = []backdrop.Lab{part(0, 0.48, 0.52, 0.81, 0.15), part(1, 0.20, 0.25, 0.93, 0.12), part(2, 0.46, 0.52, 0.84, 0.15), part(3, 0.14, 0.19, 0.95, 0.10)}
		}
		width, height, name := 64, 40, "full"
		if sf.mini {
			width, height, name = 112, 16, "mini"
		}
		if sf.name != "" {
			name = sf.name
		}
		field := a.fx.mesh[name]
		if field == nil {
			if a.fx.mesh == nil {
				a.fx.mesh = map[string]*liquid{}
			}
			field = &liquid{img: image.NewRGBA(image.Rect(0, 0, width, height))}
			a.fx.mesh[name] = field
		}
		// Repainted only when the colours or the step of time changed.
		step := int(t * 30)
		key := uint64(step)*31 + uint64(len(tones))
		for _, tone := range tones {
			cr, cg, cb := tone.RGB()
			key = key*1099511628211 + uint64(cr)<<16 + uint64(cg)<<8 + uint64(cb)
		}
		if field.bitmap == nil || field.key != key {
			field.key = key
			backdrop.Mesh(field.img, float64(step)/30*pace+7, tones, !wash)
			if field.bitmap == nil {
				field.bitmap = ui.NewBitmap(field.img)
			} else {
				field.bitmap.Update(field.img)
			}
		}
		p.Clip(r, sf.radius, func() { p.Image(field.bitmap, r, ui.FillBox) })
		if wash {
			vertical(p, r, sf.radius, ui.GradientStop{Color: black.Alpha(0), At: 0.45}, ui.GradientStop{Color: black.Alpha(0.3), At: 1})
		}
		sink()

	case "glow":
		now := t + 7
		sin := func(v float64) float32 { return float32(math.Sin(v)) }
		if sf.mini {
			ground := sf.fit(0, 0.17, 0.21, 0.08)
			if !sf.dark {
				ground = sf.fit(0, 0.93, 0.95, 0.05)
			}
			p.Fill(r, labColor(ground, 1), sf.radius)
			p.Clip(r, sf.radius, func() {
				for i := range 4 {
					n := float64(i)
					c := sf.fit(i, 0.50, 0.52, 0.19)
					if !sf.dark {
						c = sf.fit(i, 0.80, 0.84, 0.17)
					}
					light(p, r, sf.radius, 0.5+0.52*sin(now*(0.55+0.13*n)+n*1.9), 0.5+0.5*float32(math.Cos(now*(0.8+0.11*n)+n*2.3)),
						r.H*(2.1+0.7*sin(now*0.9+n*1.7)), c, 0.9)
				}
				if sf.dark {
					p.Fill(r, black.Alpha(0.22), sf.radius)
				}
			})
			p.Stroke(r, labColor(sf.fit(1, 0.50, 0.52, 0.19), 0.6), sf.radius, 1.5)
			return
		}
		ground := sf.fit(0, 0.15, 0.19, 0.14)
		if !sf.dark {
			ground = sf.fit(0, 0.93, 0.95, 0.05)
		}
		if sf.black {
			p.Fill(r, black, sf.radius)
		} else {
			p.Fill(r, labColor(ground, 1), sf.radius)
		}
		for i, index := range []int{0, 1, 2, 0, 3} {
			c := sf.fit(index, 0.44, 0.52, 0.17)
			if !sf.dark {
				c = sf.fit(index, 0.80, 0.86, 0.15)
			}
			n := float64(i)
			speed := 0.22 + n*0.04
			light(p, r, sf.radius, 0.5+0.46*sin(now*speed+n*2.1), 0.5+0.46*float32(math.Cos(now*speed*0.83+n*1.3)),
				r.W*(0.62+0.1*sin(now*0.3+n)), c, 0.62)
		}
		if sf.dark {
			vertical(p, r, sf.radius, ui.GradientStop{Color: black.Alpha(0.14), At: 0},
				ui.GradientStop{Color: black.Alpha(0.22), At: 0.45}, ui.GradientStop{Color: black.Alpha(0.5), At: 1})
		}
		sink()

	case "halo":
		ground := sf.fit(0, 0.12, 0.15, 0.06)
		if !sf.dark {
			ground = sf.fit(0, 0.95, 0.96, 0.05)
		}
		if sf.black {
			p.Fill(r, black, sf.radius)
		} else {
			p.Fill(r, labColor(ground, 1), sf.radius)
		}
		energy := a.pulse(t, sf.moving)
		pool := sf.tone(2, 0.36, 0.46)
		p.Clip(r, sf.radius, func() {
			light(p, r, sf.radius, 0.2+0.12*float32(energy), 0.98, max(r.W, r.H)*0.8, pool, 0.26+0.16*float32(energy))
			if sf.mini {
				a.halo(p, sf, sf.outline, 14, t)
			}
		})
		sink()

	default: // album gradient
		top := sf.tone(0, 0.49, 0.54)
		bottom := sf.tone(1, 0.16, 0.20)
		if sf.black {
			bottom = backdrop.Lab{}
		}
		angle := float32(180)
		if sf.mini {
			angle = 90
		}
		p.FillGradient(r, ui.LinearGradient{From: labColor(top, 1), To: labColor(bottom, 1), Angle: angle, Oklab: true}, sf.radius)
	}
}

// pulse moves the halo's energy after the music: quick to rise, slower to
// fall, sending a ripple out on each beat. Without music it breathes.
func (a *App) pulse(t float64, live bool) float64 {
	if !live {
		a.fx.ripples = a.fx.ripples[:0]
		a.fx.energy = (math.Sin(t*1.25)+1)/2*0.5 + 0.2
		return a.fx.energy
	}
	level := float64(a.player.Level())
	rise := 0.11
	if level > a.fx.energy {
		rise = 0.5
		last := len(a.fx.ripples)
		if level > a.fx.energy+0.1 && (last == 0 || t-a.fx.ripples[last-1] > 0.3) {
			a.fx.ripples = append(a.fx.ripples, t)
		}
	}
	a.fx.energy += (level - a.fx.energy) * rise
	for len(a.fx.ripples) > 0 && t-a.fx.ripples[0] > 1.7 {
		a.fx.ripples = a.fx.ripples[1:]
	}
	return a.fx.energy
}

// halo draws the glow around the cover, whose box is at and whose corners are
// corner round, and the ripples the beats sent out.
func (a *App) halo(p *ui.Painter, sf surface, at ui.Rect, corner float32, t float64) {
	energy := float32(a.fx.energy)
	glow, ripple := sf.tone(0, 0.50, 0.56), sf.tone(1, 0.52, 0.56)
	reach := at.W / 2
	grown := func(by float32) (ui.Rect, float32) {
		return ui.Rect{X: at.X - by, Y: at.Y - by, W: at.W + 2*by, H: at.H + 2*by}, corner + by
	}
	swell := 0.6 + 0.6*energy
	for n := range 14 {
		step := float32(n) / 14
		box, radius := grown(reach * (0.03 + 0.55*step) * swell)
		p.Fill(box, labColor(glow, (0.040+0.055*energy)*(1-step)), radius)
	}
	box, radius := grown(3)
	p.Stroke(box, labColor(ripple, 0.18+0.62*energy), radius, 1+1.5*energy)
	for _, born := range a.fx.ripples {
		age := float32(max(0, min(1, (t-born)/1.7)))
		travelled := 1 - (1-age)*(1-age)
		strength := (1 - age) * (1 - age) * min(1, age*8)
		box, radius := grown(reach * (0.05 + 0.75*travelled))
		p.Stroke(box, labColor(ripple, 0.85*strength), radius, 1.5)
	}
}

// ----- the bars beside a playing song -----

// equalizerBars are three bars that dance while the song plays.
func (a *App) equalizerBars(c *ui.Context, size float32, ink ui.Color) {
	move := a.player.Playing() && !a.still(c)
	ui.Box(c).Size(size, size).Label("Playing").Draw(func(p *ui.Painter, r ui.Rect) {
		t := float64(time.Now().UnixMilli()%100000) / 1000
		if move {
			p.AnimationFrameRate(30)
		}
		width := r.W / 5
		for i := range 3 {
			level := []float64{0.55, 0.9, 0.7}[i]
			if move {
				level = 0.25 + 0.75*math.Abs(math.Sin(t*(4.1+float64(i)*1.3)+float64(i)*2))
			}
			h := r.H * float32(level)
			p.Fill(ui.Rect{X: r.X + float32(i)*width*2, Y: r.Y + r.H - h, W: width, H: h}, ink, width/2)
		}
	})
}
