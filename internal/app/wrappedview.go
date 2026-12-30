package app

import (
	"bytes"
	"image/png"
	"log"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/fsutil"
	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// The chapters of Wrapped, one at a time over the sky, each gliding into the
// next.

var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

func (a *App) replayView(c *ui.Context, s theme.Scheme) {
	// It closes when the season does, even if it was left open.
	if c.Shortcut(0, ui.KeyEscape) || !a.wrappedAccess().open {
		a.replay.open = false
		return
	}
	if c.Shortcut(0, ui.KeyRight) || c.Shortcut(0, ui.KeySpace) {
		a.replayStep(1)
	}
	if c.Shortcut(0, ui.KeyLeft) {
		a.replayStep(-1)
	}
	a.autoTurn(c)
	n := a.replay.chapter
	if n != a.replay.shown {
		a.replay.autoSince = time.Now()
		a.replay.way = 1
		if n < a.replay.shown {
			a.replay.way = -1
		}
		a.replay.shown, a.replay.since = n, time.Now()
	}
	// The chapter's figures rise over its first moments.
	const rise = 1400 * time.Millisecond
	a.replay.risen = 1
	still := a.still(c)
	if passed := time.Since(a.replay.since); passed < rise && !still {
		a.replay.risen = ui.EaseOut(float32(passed) / float32(rise))
		c.AnimationFrame()
	}
	panel := ui.Column(c.Key("replay")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(night)
	// The keyboard comes here: left behind, Space would press the button that
	// opened it once more.
	panel.Focusable()
	if !a.replay.focused {
		panel.Focus()
		a.replay.focused = true
	}
	// The wheel turns the chapters, one per flick.
	panel.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || math.Abs(float64(ev.DY)) < 1 {
			return false
		}
		if time.Since(a.replay.turned) > 700*time.Millisecond {
			a.replay.turned = time.Now()
			if ev.DY > 0 {
				a.replayStep(1)
			} else {
				a.replayStep(-1)
			}
			c.Invalidate()
		}
		return true
	})
	colours := skies[n%len(skies)]
	ease := ui.Animation{Duration: 1100 * time.Millisecond, Oklab: true, NonMotion: true}
	near := panel.AnimateColor("near", ui.Hex(colours[0]), ease)
	far := panel.AnimateColor("far", ui.Hex(colours[1]), ease)
	drift := float32(n)
	if !still {
		drift = panel.AnimateTo("drift", float32(n), ui.Animation{Duration: 1100 * time.Millisecond, Ease: settle})
	}
	panel.Draw(func(p *ui.Painter, r ui.Rect) {
		at := 0.0
		if !still {
			p.AnimationFrameRate(30)
			at = seconds()
		}
		drawSky(p, r, near, far, drift*0.22, at, 240)
	})
	d := &a.replay.year
	panel.Children(func() {
		bar := c.TitleBar()
		ui.Column(c).Gap(14).Padding(bar.Height+8, 28, 0, 28).Shrink(0).DragWindow().Children(func() {
			ui.Row(c.Key("progress")).Gap(6).Label("Chapter " + itoa(n+1) + " of " + itoa(len(a.replay.cards))).Children(func() {
				for i := range a.replay.cards {
					dot := ui.ButtonBase(c.Key(i)).Column().Grow(1).Height(10).Justify(ui.Center).AlignItems(ui.Stretch).Cursor(ui.CursorPointer).Label("Go to chapter " + itoa(i+1))
					fill := white.Alpha(0.18)
					if i < n || i == n && !a.turning() {
						fill = white.Alpha(0.85)
					}
					dot.Children(func() {
						bar := ui.Box(c).Height(3).Radius(2).Background(fill)
						// While it plays by itself, the bar tells how long is left.
						if i == n && a.turning() {
							done := min(1, float32(time.Since(a.replay.autoSince))/float32(chapterHold))
							bar.Draw(func(p *ui.Painter, r ui.Rect) {
								p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * done, H: r.H}, white.Alpha(0.85), 2)
							})
						}
					})
					if dot.Clicked() {
						a.replay.chapter = i
					}
				}
			})
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				line(c, "MUSEFLOW WRAPPED · "+strings.ToUpper(d.period()), 11.5, 800, white.Alpha(0.7)).LetterSpacing(3).Grow(1)
				line(c, itoa(n+1)+" / "+itoa(len(a.replay.cards)), 12, 800, white.Alpha(0.6)).Margin(0, 14, 0, 0)
				icon, label := icons.PlayFill, "Auto-play"
				if a.replay.auto {
					icon, label = icons.PauseFill, "Pause auto-play"
				}
				if iconButton(c, "auto-replay", label, icon, 38, white, white.Alpha(0.12)).Margin(0, 10, 0, 0).Clicked() {
					a.replay.auto, a.replay.autoSince = !a.replay.auto, time.Now()
				}
				if iconButton(c, "close-replay", "Close Wrapped", icons.X, 38, white, white.Alpha(0.12)).Clicked() {
					a.replay.open = false
				}
			})
		})
		// The chapters pass each other: the old one lifts away as the new one
		// rises. Blurring or scaling a whole page of large type drops frames.
		way := float32(a.replay.way)
		change := ui.ElementTransition{Duration: 620 * time.Millisecond, Ease: arrive, ExitDuration: 240 * time.Millisecond, ExitEase: leave,
			Enter: &ui.Motion{Y: 56 * way}, Exit: &ui.Motion{Y: -40 * way}}
		if still {
			change.Duration, change.ExitDuration = -1, -1
		}
		stage := ui.Box(c.Key("chapters")).Grow(1).MinHeight(0)
		stage.Children(func() {
			ui.Column(c.Key("chapter-"+itoa(n))).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Gap(14).Padding(8, 92, 8, 92).
				Transition(change).Children(func() { a.replay.cards[n](c, s) })
			ui.Box(c.Key("turn-back")).Absolute().Left(24).Top(0).Bottom(0).Justify(ui.Center).Children(func() {
				if arrow(c, s, "replay-back", "Previous chapter", icons.CaretLeft, 48, n > 0) {
					a.replayStep(-1)
				}
			})
			ui.Box(c.Key("turn-on")).Absolute().Right(24).Top(0).Bottom(0).Justify(ui.Center).Children(func() {
				if arrow(c, s, "replay-next", "Next chapter", icons.CaretRight, 48, n < len(a.replay.cards)-1) {
					a.replayStep(1)
				}
			})
		})
		ui.Box(c).Height(20).Shrink(0)
	})
}

func overline(c *ui.Context, label string) {
	line(c, label, 12.5, 800, white.Alpha(0.66)).LetterSpacing(5)
}

// huge is the thin, very large figure of a chapter.
func huge(c *ui.Context, value string, size float32) {
	// The glow is a gradient behind the figure. A blurred shadow of letters
	// this large is worked out on the processor, again at every step of a page
	// turn, and held the turn up.
	glow := ui.Hex("#9d86ff")
	ui.Box(c).PaddingX(size * 0.3).Draw(func(p *ui.Painter, r ui.Rect) {
		// A square round the figure, so the light has faded out before it
		// reaches any edge.
		square := ui.Rect{X: r.X, Y: r.Y + r.H/2 - r.W/2, W: r.W, H: r.W}
		p.FillRadialGradient(square, ui.RadialGradient{Oklab: true, Center: ui.Point{X: 0.5, Y: 0.5}, Radius: r.W / 2,
			Stops: []ui.GradientStop{{Color: glow.Alpha(0.28), At: 0}, {Color: glow.Alpha(0.1), At: 0.5}, {Color: glow.Alpha(0), At: 1}}}, 0)
	}).Children(func() {
		ui.Text(c, value).FontSize(size).FontWeight(200).TextColor(white).SingleLine().LineHeight(1.05)
	})
}

// replayCards are the chapters there is something to say in.
func (a *App) replayCards() []func(c *ui.Context, s theme.Scheme) {
	d := &a.replay.year
	a.replay.quizAt = -1
	cards := []func(c *ui.Context, s theme.Scheme){
		func(c *ui.Context, s theme.Scheme) {
			label, size := "YOUR YEAR IN ORBIT", float32(240)
			if d.all {
				label, size = "YOUR TIME IN ORBIT", 160
			}
			overline(c, label)
			huge(c, d.period(), size)
			drew := grouped(d.plays) + " plays drew this sky."
			if d.source != "" {
				drew = d.madeFrom()
			}
			text(c, drew+" Turn the pages with the arrows, the keys or the wheel.", 15, 600, white.Alpha(0.75)).TextAlign(ui.Center)
			ui.Box(c).Height(10)
			if button(c, "wrapped-begin", "Begin", icons.PlayFill, white, night).Clicked() {
				a.replayStep(1)
			}
		},
	}
	add := func(when bool, chapter func(c *ui.Context, s theme.Scheme)) {
		if when {
			cards = append(cards, chapter)
		}
	}
	// An account's year has a ranking and nothing about when.
	if d.source != "" {
		add(len(d.top) > 0, a.chapterTopSong)
		add(len(d.top) > 1, a.chapterSongs)
		add(len(d.artists) > 0, a.chapterSun)
		add(len(d.artists) > 2, a.chapterConstellation)
		add(len(d.albums) > 2, a.chapterAlbums)
		add(len(d.everyone) > 8, a.chapterGalaxy)
		return append(cards, a.chapterSign, a.chapterEnd)
	}
	add(true, a.chapterTime)
	add(d.minutes >= 60, a.chapterNonstop)
	add(!d.all && len(d.days) > 1, a.chapterCalendar)
	add(d.inDay > 2, a.chapterBurst)
	add(d.streak > 1, a.chapterStreak)
	add(d.firstID != 0, a.chapterFirst)
	// The question comes before the answer is shown.
	if len(d.top) > 2 && d.top[0].plays > d.top[1].plays {
		a.replay.quizAt = len(cards)
		add(true, a.chapterQuiz)
	}
	add(len(d.top) > 0, a.chapterTopSong)
	add(len(d.top) > 1, a.chapterSongs)
	add(d.repeats > 2, a.chapterRepeat)
	add(len(d.artists) > 0, a.chapterSun)
	add(len(d.artists) > 2, a.chapterConstellation)
	add(!d.all && len(d.artists) > 2 && len(d.race.months) > 1, a.chapterRace)
	add(len(d.albums) > 2, a.chapterAlbums)
	add(len(d.everyone) > 8, a.chapterGalaxy)
	add(true, a.chapterWeek)
	return append(cards, a.chapterClock, a.chapterSign, a.chapterEnd)
}

// chapterTime is the minutes, ringed by the twelve months.
func (a *App) chapterTime(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "TIME IN ORBIT")
	_, height := c.Size()
	side := max(300, min(height-295, 500))
	most, best := 1.0, 0
	for i, m := range d.months {
		if m > most {
			most, best = m, i
		}
	}
	risen := a.replay.risen
	ring := ui.Box(c.Key("months")).Size(side, side).Shrink(0).Label("Minutes by month")
	ring.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
		radius := float64(r.W)/2 - 34
		arc := func(from, sweep float64, width float32, c ui.Color) {
			var path ui.Path
			for i := range 25 {
				angle := from + sweep*float64(i)/24
				x, y := float32(cx+radius*math.Cos(angle)), float32(cy+radius*math.Sin(angle))
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			p.StrokePath(&path, width, c)
		}
		slot := 2 * math.Pi / 12
		for i, minutes := range d.months {
			from := -math.Pi/2 + float64(i)*slot + 0.05
			arc(from, slot-0.1, 10, white.Alpha(0.09))
			share := float32(minutes/most) * max(0, min(1, risen*2-float32(i)/14))
			if share > 0.01 {
				glow := ui.Hex("#9d86ff")
				if i == best {
					glow = ui.Hex("#ffd479")
				}
				arc(from, slot-0.1, 12+22*share, glow.Alpha(0.18))
				arc(from, (slot-0.1)*float64(share), 10, glow)
			}
		}
	})
	ring.Children(func() {
		for i, name := range monthNames {
			angle := -math.Pi/2 + (float64(i)+0.5)*2*math.Pi/12
			radius := float64(side)/2 - 8
			ui.Box(c.Key(name)).Absolute().Left(float32(float64(side)/2+radius*math.Cos(angle)) - 16).
				Top(float32(float64(side)/2+radius*math.Sin(angle)) - 8).Width(32).Center().Children(func() {
				line(c, name[:1], 11, 800, white.Alpha(0.6))
			})
		}
		ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
			huge(c, grouped(int(d.minutes*float64(risen)+0.5)), side*0.19)
			label := "minutes of music"
			if d.estimated() {
				label = "minutes of music, about"
			}
			line(c, label, 14, 700, white.Alpha(0.75))
		})
	})
	note := grouped(d.songs) + " songs by " + grouped(d.names) + " artists"
	if d.minutes >= 1 {
		note += " · " + monthNames[best] + " shone brightest"
	}
	text(c, note, 15, 600, white.Alpha(0.8))
	if d.estimated() {
		text(c, grouped(d.untimed)+" plays had no listening time saved, so each counts as the whole song.", 12, 600, white.Alpha(0.5))
	}
}

// orbit is where the sun's songs are at a moment: x, y and width of each.
func orbit(r ui.Rect, n int, at float64) [][3]float32 {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := make([][3]float32, n)
	for i := range n {
		radius := float64(r.W) * (0.25 + 0.235*float64(i)/float64(max(1, n-1)))
		angle := float64(i)*2.2 + at*(0.22-0.025*float64(i))
		out[i] = [3]float32{cx + float32(radius*math.Cos(angle)), cy + float32(radius*0.62*math.Sin(angle)), r.W * (0.135 - 0.009*float32(i))}
	}
	return out
}

// chapterSun is the top artist, with their songs going round.
func (a *App) chapterSun(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	artist := d.artists[0]
	width, height := c.Size()
	side := max(340, min(height-190, width*0.46, 620))
	songs := artist.songs[:min(5, len(artist.songs))]
	face, ok := a.track(songs[0])
	if !ok {
		return
	}
	for _, f := range a.lists.followed {
		if sameName(f.Name, artist.name) && f.Image != "" {
			face = library.Track{Video: f.ID, Art: f.Image, Title: artist.name}
			break
		}
	}
	risen := a.replay.risen
	still := a.still(c)
	ui.Row(c).Gap(48).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(min(360, width*0.3)).Gap(10).AlignItems(ui.Start).Children(func() {
			overline(c, "YOUR SUN")
			text(c, artist.name, 52, 800, white).LineHeight(1.1).MaxLines(3)
			when := " this year"
			if d.all {
				when = " in all"
			} else if d.source != "" {
				when = " of your year"
			}
			text(c, d.tally(artist.plays)+when+". Everything else went round them.", 15, 600, white.Alpha(0.75))
			ui.Box(c).Height(6)
			if button(c, "wrapped-play-artist", "Play "+artist.name, icons.PlayFill, white, night).Clicked() {
				a.playList(artist.songs, 0)
			}
		})
		system := ui.Box(c.Key("system")).Size(side, side).Shrink(0).Label("Songs in orbit")
		at := 0.0
		if !still {
			at = seconds()
		}
		hover := -1
		if x, y, over := system.PointerPosition(); over {
			hover = nearest(orbit(ui.Rect{W: side, H: side}, len(songs), at), x, y)
		}
		if hover >= 0 {
			// A planet under the pointer is named.
			a.replay.named = songs[hover]
		}
		system.Draw(func(p *ui.Painter, r ui.Rect) {
			now := 0.0
			if !still {
				p.AnimationFrameRate(30)
				now = seconds()
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			places := orbit(r, len(songs), now)
			for i := range places {
				radius := float64(r.W) * (0.25 + 0.235*float64(i)/float64(max(1, len(songs)-1)))
				var path ui.Path
				for k := range 73 {
					angle := float64(k) / 72 * 2 * math.Pi
					x, y := cx+float32(radius*math.Cos(angle)), cy+float32(radius*0.62*math.Sin(angle))
					if k == 0 {
						path.MoveTo(x, y)
					} else {
						path.LineTo(x, y)
					}
				}
				p.StrokePath(&path, 1, white.Alpha(0.14*risen))
			}
			// Those behind the sun are drawn first.
			sun := func() { a.orbitPicture(p, face, cx, cy, r.W*0.3*(0.7+0.3*risen), ui.Hex("#ffb347")) }
			planets := func(front bool) {
				for i, pt := range places {
					if (pt[1] >= cy) != front {
						continue
					}
					if t, ok := a.track(songs[i]); ok {
						a.orbitPicture(p, t, pt[0], pt[1], pt[2]*risen, ui.Hex("#9d86ff"))
					}
				}
			}
			planets(false)
			sun()
			planets(true)
		})
	})
	caption := "Point at a world to see its name."
	if t, ok := a.track(a.replay.named); ok {
		caption = t.Title
	}
	line(c, caption, 14, 700, white.Alpha(0.7)).MaxWidth(width - 200)
}

// chapterSongs are the five brightest.
func (a *App) chapterSongs(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "YOUR BRIGHTEST STARS")
	title := "The songs you went back to"
	if d.source != "" {
		title = "The songs of your year"
	}
	text(c, title, 34, 800, white)
	ui.Box(c).Height(4)
	most := max(1, d.top[0].plays)
	// The five fit a short window too.
	_, height := c.Size()
	tall := max(56, min(76, (height-290)/5))
	ui.Column(c).Width(760).Gap(8).Children(func() {
		for i, item := range d.top {
			t, ok := a.track(item.id)
			if !ok {
				continue
			}
			row := ui.Row(c.Key(i)).Height(tall).Gap(18).AlignItems(ui.Center).Padding(0, 20, 0, 12).
				Radius(theme.RadiusFull).Background(white.Alpha(0.06))
			if !a.still(c) {
				arriving := ui.Animation{Spring: ui.Snappy.Spring, Delay: time.Duration(i) * 110 * time.Millisecond}
				row.Transition(ui.ElementTransition{Animation: &arriving, Enter: &ui.Motion{X: 70, Blur: 6}})
			}
			// How much of a star it was: a beam behind the row.
			share := float32(item.plays) / float32(most) * a.replay.risen
			if d.source != "" { // by place, there being no counts
				share = float32(len(d.top)-i) / float32(len(d.top)) * a.replay.risen
			}
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ui.Hex("#9d86ff").Alpha(0.05), At: 0}, {Color: ui.Hex("#9d86ff").Alpha(0.3), At: 1},
				}}, r.H/2)
			})
			row.Children(func() {
				a.cover(c, t, tall-20, tall-20, (tall-20)/2, 128)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).AlignItems(ui.Start).Children(func() {
					line(c, t.Title, 16, 800, white)
					line(c, t.Artist, 13, 600, white.Alpha(0.66))
				})
				if d.source == "" {
					line(c, plays(item.plays), 13.5, 800, white.Alpha(0.85))
				}
				// Only this plays: a press on the row is often one meant to
				// look, or to turn the page.
				if iconButton(c, "play-row", "Play "+t.Title, icons.PlayFill, 38, white, white.Alpha(0.14)).Clicked() {
					a.playFrom([]int{t.ID}, t.ID)
				}
				ui.Text(c, itoa(i+1)).FontSize(34).FontWeight(200).TextColor(white.Alpha(0.6)).Width(30).TextAlign(ui.End)
			})
		}
	})
}

// shape is where the eight stars of the constellation sit, in its box.
var shape = [][2]float32{{0.46, 0.42}, {0.22, 0.24}, {0.72, 0.2}, {0.66, 0.68}, {0.1, 0.62}, {0.9, 0.5}, {0.34, 0.76}, {0.52, 0.1}}

// chapterConstellation joins the top artists, each a star as large as they
// were played.
func (a *App) chapterConstellation(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "YOUR CONSTELLATION")
	width, height := c.Size()
	w, h := min(width-220, 1100), max(300, min(height-230, 560))
	most := float64(max(1, d.artists[0].plays))
	var stars [][3]float32
	for i, artist := range d.artists {
		size := 44 + 92*float32(math.Sqrt(float64(artist.plays)/most))
		stars = append(stars, [3]float32{shape[i][0] * w, shape[i][1] * h, size * min(1, h/520)})
	}
	risen := a.replay.risen
	sky := ui.Box(c.Key("constellation")).Size(w, h).Shrink(0).Label("Your artists")
	hover := -1
	if x, y, over := sky.PointerPosition(); over {
		hover = nearest(stars, x, y)
	}
	sky.Draw(func(p *ui.Painter, r ui.Rect) {
		// The lines draw themselves from star to star.
		lines := risen * float32(len(stars))
		order := []int{4, 1, 0, 2, 5, 3, 6, 4, 0, 7}
		for k := 0; k+1 < len(order); k++ {
			i, j := order[k], order[k+1]
			part := max(0, min(1, lines-float32(k)*0.7))
			if i >= len(stars) || j >= len(stars) || part <= 0 {
				continue
			}
			x0, y0 := r.X+stars[i][0], r.Y+stars[i][1]
			x1, y1 := x0+(stars[j][0]-stars[i][0])*part, y0+(stars[j][1]-stars[i][1])*part
			var path ui.Path
			path.MoveTo(x0, y0)
			path.LineTo(x1, y1)
			p.StrokePath(&path, 1.4, white.Alpha(0.28))
		}
		for i, star := range stars {
			t, ok := a.track(d.artists[i].songs[0])
			if !ok {
				continue
			}
			grow := max(0, min(1, risen*2.2-float32(i)*0.14))
			if i == hover {
				grow *= 1.12
			}
			a.orbitPicture(p, t, r.X+star[0], r.Y+star[1], star[2]*grow, ui.Hex("#8fd3ff"))
		}
	})
	sky.Children(func() {
		for i, artist := range d.artists {
			ui.Box(c.Key(artist.name)).Absolute().Left(stars[i][0] - 90).Top(stars[i][1] + stars[i][2]/2 + 8).Width(180).Center().PassThrough().
				Children(func() {
					ink := white.Alpha(0.82)
					if i == hover {
						ink = white
					}
					line(c, artist.name, 13, 800, ink).MaxWidth(180)
					line(c, d.tally(artist.plays), 11.5, 600, white.Alpha(0.55))
				})
		}
	})
}

// chapterClock is the day as a dial of light.
func (a *App) chapterClock(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "WHEN YOUR SKY LIT UP")
	_, height := c.Size()
	side := max(280, min(height-300, 440))
	most := max(1, d.hours[d.peak])
	risen := a.replay.risen
	dial := ui.Box(c.Key("hours")).Size(side, side).Shrink(0).Label("Plays by hour of the day")
	dial.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
		inner, reach := float64(r.W)*0.23, float64(r.W)*0.19
		for hour, n := range d.hours {
			angle := -math.Pi/2 + float64(hour)/24*2*math.Pi
			grown := float64(max(0, min(1, risen*2-float32(hour)/30)))
			length := 6 + reach*float64(n)/float64(most)*grown
			ink := white.Alpha(0.45)
			if hour >= 18 || hour < 6 {
				ink = ui.Hex("#9d86ff")
			}
			if hour == d.peak {
				ink = ui.Hex("#ffd479")
			}
			var path ui.Path
			path.MoveTo(float32(cx+inner*math.Cos(angle)), float32(cy+inner*math.Sin(angle)))
			path.LineTo(float32(cx+(inner+length)*math.Cos(angle)), float32(cy+(inner+length)*math.Sin(angle)))
			p.StrokePath(&path, float32(r.W)*0.022, ink)
		}
	})
	dial.Children(func() {
		ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
			huge(c, clockName(d.peak), side*0.13)
			line(c, "your hour", 13, 700, white.Alpha(0.7))
		})
	})
	mood := "Daylight was your time."
	if d.night >= 0.35 {
		mood = "You are a creature of the night."
	}
	text(c, mood, 22, 800, white)
	if d.inDay > 0 {
		text(c, "Biggest day "+d.day.Format("2 January")+", "+plays(d.inDay)+" · longest run "+itoa(d.streak)+" "+map[bool]string{true: "day", false: "days"}[d.streak == 1], 14, 600, white.Alpha(0.72))
	}
}

func clockName(hour int) string {
	suffix := " am"
	if hour >= 12 {
		suffix = " pm"
	}
	h := hour % 12
	if h == 0 {
		h = 12
	}
	return itoa(h) + suffix
}

// chapterSign names the kind of listener they were.
func (a *App) chapterSign(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	heading := "YOUR SIGN THIS YEAR"
	if d.all {
		heading = "YOUR SIGN"
	}
	overline(c, heading)
	huge(c, d.sign, 68)
	text(c, d.about, 16, 600, white.Alpha(0.8)).TextAlign(ui.Center).MaxWidth(560)
	ui.Box(c).Height(14)
	type measure struct {
		name, note string
		value      float32
	}
	meters := []measure{
		{"Loyalty", "how much went to your favourite", d.loyalty},
		{"Exploring", "how often you chose something new", d.explore},
		{"Night owl", "how much played after nine at night", d.night},
	}
	if d.source != "" {
		meters = []measure{
			{"Loyalty", "how many of the songs are your favourite artist's", d.loyalty},
			{"Exploring", "how many different artists the songs are by", d.explore},
		}
	}
	ui.Column(c).Width(520).Gap(16).Children(func() {
		for _, meter := range meters {
			ui.Column(c.Key(meter.name)).Gap(6).Children(func() {
				ui.Row(c).Children(func() {
					line(c, meter.name, 14, 800, white).Grow(1)
					line(c, itoa(int(meter.value*100*a.replay.risen+0.5))+"%", 14, 800, white)
				})
				share := max(0.01, min(1, meter.value)) * a.replay.risen
				ui.Box(c).Height(6).Radius(3).Background(white.Alpha(0.14)).Label(meter.name).Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
						{Color: ui.Hex("#6fd8ff"), At: 0}, {Color: ui.Hex("#b79bff"), At: 1},
					}}, 3)
				})
				line(c, meter.note, 11.5, 600, white.Alpha(0.5))
			})
		}
	})
}

const posterWidth, posterHeight = 540, 690

// wrappedPoster is the year on one card, to keep or send.
func (a *App) wrappedPoster(c *ui.Context) {
	d := &a.replay.year
	card := ui.Column(c.Key("poster")).Size(posterWidth, posterHeight).Shrink(0).Radius(theme.RadiusXXL).Clip().
		Padding(30, 34, 26, 34).Gap(14)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, theme.RadiusXXL, func() { drawSky(p, r, ui.Hex("#5b3fd1"), ui.Hex("#c2607a"), 0, 3, 130) })
		p.Stroke(r, white.Alpha(0.18), theme.RadiusXXL, 1)
	})
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Image(c, mark).Size(22, 22)
			line(c, "MUSEFLOW WRAPPED", 11, 800, white.Alpha(0.75)).LetterSpacing(3).Grow(1)
			line(c, d.period(), 20, 200, white)
		})
		huge(c, d.sign, 38)
		list := func(label string, names []string) {
			ui.Column(c.Key(label)).Grow(1).MinWidth(0).Gap(5).Children(func() {
				line(c, label, 11, 800, white.Alpha(0.6)).LetterSpacing(2)
				for i, name := range names {
					line(c, itoa(i+1)+"  "+name, 13.5, 700, white).MaxWidth(220)
				}
			})
		}
		var artists, top []string
		for _, artist := range d.artists[:min(5, len(d.artists))] {
			artists = append(artists, artist.name)
		}
		for _, song := range d.top {
			top = append(top, song.name)
		}
		if len(d.artists) > 0 {
			if t, ok := a.track(d.artists[0].songs[0]); ok {
				ui.Row(c).Justify(ui.Center).Children(func() {
					a.cover(c, t, 214, 214, 107, 320).Shadow(0, 0, 60, 8, ui.Hex("#ffb347").Alpha(0.45))
				})
			}
		}
		ui.Row(c).Gap(18).AlignItems(ui.Start).Children(func() {
			list("TOP ARTISTS", artists)
			list("TOP SONGS", top)
		})
		ui.Spacer(c)
		ui.Row(c.Key("habits")).Gap(18).Children(func() {
			if d.source != "" {
				line(c, d.madeFrom(), 11, 700, white.Alpha(0.6))
				return
			}
			for _, fact := range [][2]string{{grouped(len(d.days)), "days with music"}, {grouped(d.streak), "days in a row"}, {clockName(d.peak), "favourite hour"}} {
				ui.Column(c.Key(fact[1])).Grow(1).Basis(0).Gap(2).Children(func() {
					line(c, fact[0], 26, 200, white)
					line(c, fact[1], 11, 700, white.Alpha(0.6))
				})
			}
		})
		ui.Row(c.Key("totals")).Gap(18).Children(func() {
			fact := func(value, label string) {
				ui.Column(c.Key(label)).Grow(1).Basis(0).Gap(2).Children(func() {
					line(c, value, 26, 200, white)
					line(c, label, 11, 700, white.Alpha(0.6))
				})
			}
			label := "minutes"
			if d.estimated() {
				label = "minutes, about"
			}
			if d.source == "" {
				fact(grouped(int(d.minutes+0.5)), label)
			}
			fact(grouped(d.songs), "songs")
			fact(grouped(d.names), "artists")
		})
	})
}

// posterPicture draws the poster off screen, twice its size.
func (a *App) posterPicture() ([]byte, error) {
	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.uiTheme)
		ui.Column(c).Fill().Background(night).Center().Children(func() { a.wrappedPoster(c) })
	}, posterWidth+40, posterHeight+40)
	tester.SetScale(2)
	// Covers are read as they are first drawn; give them a moment.
	for range 40 {
		tester.Frame()
		tester.Image()
		if a.art == nil || !a.art.Waiting() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	tester.Advance(time.Second)
	var out bytes.Buffer
	err := png.Encode(&out, tester.Image())
	return out.Bytes(), err
}

func (a *App) savePoster() {
	data, err := a.posterPicture()
	if err != nil {
		a.say("Could not draw the picture: " + err.Error())
		return
	}
	win, year := a.win, itoa(a.replay.year.year)
	a.run(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "Save your Wrapped",
			DefaultPath: "museflow-wrapped-" + year + ".png", Filters: []mygo.FileFilter{{Name: "Picture", Extensions: []string{"png"}}}})
		if err != nil || path == "" {
			return
		}
		err = fsutil.WriteFileAtomic(path, data)
		a.update(func() {
			if err != nil {
				log.Printf("saving the poster: %v", err)
				a.say("Could not save: " + err.Error())
			} else {
				a.say("Picture saved")
			}
		})
	})
}

func (a *App) chapterEnd(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	_, height := c.Size()
	// The poster shrinks to fit a short window.
	fit := min(1, float32(height-190)/posterHeight)
	buttons := func() {
		if len(d.top) > 0 && button(c, "replay-play-all", "Play your top songs", icons.PlayFill, white, night).Clicked() {
			ids := make([]int, len(d.top))
			for i, item := range d.top {
				ids[i] = item.id
			}
			a.replay.open = false
			a.playList(ids, 0)
		}
		if button(c, "wrapped-save", "Save as picture", icons.Download, white.Alpha(0.16), white).Clicked() {
			a.savePoster()
		}
		if button(c, "replay-again", "Watch again", icons.ArrowClockwise, white.Alpha(0.16), white).Clicked() {
			a.replay.chapter, a.replay.guess = 0, 0
		}
	}
	ui.Row(c).Gap(44).AlignItems(ui.Center).Children(func() {
		holder := ui.Box(c.Key("poster-fit")).Size(posterWidth*fit, posterHeight*fit).Shrink(0)
		holder.Children(func() {
			inner := ui.Box(c).Absolute().Left(-(posterWidth - posterWidth*fit) / 2).Top(-(posterHeight - posterHeight*fit) / 2)
			inner.Scale(fit, fit)
			inner.Children(func() { a.wrappedPoster(c) })
		})
		ui.Column(c).Gap(14).AlignItems(ui.Start).Children(func() {
			done := "THAT WAS " + itoa(d.year)
			if d.all {
				done = "THAT WAS ALL OF IT"
			}
			overline(c, done)
			text(c, "See you\nin orbit.", 44, 800, white).LineHeight(1.1)
			buttons()
		})
	})
}

// ----- the banner on Home -----

// wrappedBanner leads Home while Wrapped is in season.
func (a *App) wrappedBanner(c *ui.Context, s theme.Scheme, year int) {
	found := a.tasteNow()
	card := ui.Row(c.Key("wrapped-banner")).Margin(0, pagePad).Padding(22, 26, 22, 30).Gap(24).Wrap().AlignItems(ui.Center).
		Radius(theme.RadiusXXL).Clip().MinHeight(168)
	// Home is left open for hours, so its sky moves only under the pointer.
	move := card.Hovered() && !a.still(c)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		if move {
			p.AnimationFrameRate(24)
			now := seconds()
			if passed := now - a.banner.last; passed > 0 && passed < 0.25 {
				a.banner.at += passed
			}
			a.banner.last = now
		}
		at := a.banner.at
		p.Clip(r, theme.RadiusXXL, func() {
			drawSky(p, r, ui.Hex("#5b3fd1"), ui.Hex("#c2607a"), 0, at, 110)
			// Two rings with a world on each, beside the year.
			cx, cy := r.X+r.W*0.56, r.Y+r.H*0.5
			for i, ring := range []float32{r.H * 0.62, r.H * 1.05} {
				var path ui.Path
				for k := range 73 {
					angle := float64(k) / 72 * 2 * math.Pi
					x, y := cx+ring*float32(math.Cos(angle)), cy+ring*0.28*float32(math.Sin(angle))
					if k == 0 {
						path.MoveTo(x, y)
					} else {
						path.LineTo(x, y)
					}
				}
				p.StrokePath(&path, 1, white.Alpha(0.2))
				angle := at*(0.5-0.2*float64(i)) + float64(i)*2.4
				if i < len(found.artists) {
					if t, ok := a.track(found.artists[i].track); ok {
						a.orbitPicture(p, t, cx+ring*float32(math.Cos(angle)), cy+ring*0.28*float32(math.Sin(angle)), 34+float32(i)*8, ui.Hex("#9d86ff"))
					}
				}
			}
		})
		p.Stroke(r, white.Alpha(0.16), theme.RadiusXXL, 1)
	})
	card.Children(func() {
		ui.Column(c).Grow(1).MinWidth(300).Gap(4).AlignItems(ui.Start).Children(func() {
			line(c, "MUSEFLOW WRAPPED", 11.5, 800, white.Alpha(0.75)).LetterSpacing(4)
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				huge(c, itoa(year), 62)
				line(c, "Your year in orbit is ready", 18, 800, white)
			})
			if found.weekPlays > 0 {
				facts := plays(found.weekPlays) + " of " + songs(found.weekSongs)
				if minutes := int(found.weekMinutes + 0.5); minutes > 0 {
					facts = grouped(minutes) + " minutes · " + facts
				}
				line(c, "This week: "+facts, 12.5, 600, white.Alpha(0.7))
			}
		})
		if button(c, "home-replay", "Open Wrapped", icons.PlayFill, white, night).Height(52).PaddingX(28).Clicked() {
			a.openReplay()
		}
		if iconButton(c, "wrapped-close", "Close the Wrapped banner", icons.X, 34, white, white.Alpha(0.12)).Clicked() {
			a.closeWrappedBanner(year)
		}
	})
}
