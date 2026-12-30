package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// tint is the colour the player takes from the playing cover.
func (a *App) tint(t library.Track, fallback ui.Color) ui.Color {
	if picture := a.picture(t, 128); picture != nil {
		return picture.Accent
	}
	base, _ := placeholder(t.Album + t.Artist + t.Title)
	if base == (ui.Color{}) {
		return fallback
	}
	return base
}

// Wider than this, every button of the floating player has a place of its
// own; narrower, the less used ones are in a menu, so that nothing crowds.
const roomyBar = 1500

// playerBar is the Android mini player floating over the page, laid out as a
// PC player is: the song on the left, the controls and seek bar in the middle,
// sound and the queue on the right.
func (a *App) playerBar(c *ui.Context, s theme.Scheme) {
	t, ok := a.track(a.current)
	if !ok {
		return
	}
	width, _ := c.Size()
	bar := ui.Row(c.Key("player")).Absolute().Left(railWidth+12).Right(20).Bottom(16).Height(playerHeight).
		Padding(0, 20, 0, 16).Gap(28).AlignItems(ui.Center).Radius(theme.RadiusXL).Clip().
		Background(s.SurfaceHigh).Border(1, s.OnSurface.Alpha(0.08)).Shadow(0, 14, 40, 0, black.Alpha(0.45))
	sf := a.newSurface(c, s, bar, t, a.lib.Settings().Look.Bar, true)
	sf.radius = theme.RadiusXL
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		painted := sf
		painted.outline = ui.Rect{X: r.X + 16, Y: r.Y + (r.H-64)/2, W: 64, H: 64}
		a.paint(p, r, painted)
	})
	rise := bar.Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Y: 60}})
	a.rightMenu(c, rise, a.headedSongMenu(c, t))
	rise.Children(func() {
		ui.Row(c.Key("start")).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			art := ui.ButtonBase(c.Key("open-player")).Size(64, 64).Shrink(0).Radius(theme.RadiusMedium).Clip().
				Cursor(ui.CursorPointer).Label("Open the player").Tooltip("Open the full player")
			pressed(art, 0.94)
			art.Children(func() {
				a.cover(c, t, 64, 64, theme.RadiusMedium, 128, func() {
					if art.Hovered() {
						ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Background(black.Alpha(0.45)).
							Children(func() { ui.Icon(c, icons.CornersOut).FontSize(22).TextColor(white) })
					}
				})
			})
			if art.Clicked() {
				a.openPlayer()
			}
			change := ui.ElementTransition{Duration: 320 * time.Millisecond, Ease: arrive, ExitDuration: -1, Enter: &ui.Motion{Y: 10}}
			if a.still(c) {
				change.Duration = -1
			}
			// The names rise in as the song changes.
			ui.Column(c.Key("bar-names-" + itoa(t.ID))).Shrink(1).MinWidth(0).Gap(3).AlignItems(ui.Start).Transition(change).Children(func() {
				title := ui.ButtonBase(c.Key("bar-title")).AlignSelf(ui.Stretch).Column().AlignItems(ui.Start).Cursor(ui.CursorPointer).Label(t.Title)
				title.Children(func() { a.sliding(c, "bar-name", t.Title, 14.5, 800, s.OnSurface, false) })
				if title.Clicked() {
					a.openPlayer()
				}
				if a.loading == t.ID {
					line(c, "Loading…", 12.5, 700, s.Primary)
				} else {
					a.artistLinks(c, "bar-artist", t, 12.5, s.OnSurface.Alpha(0.7), s.OnSurface, 1)
				}
			})
			heart, color := icons.Heart, s.OnSurface
			if t.Liked {
				heart, color = icons.HeartFill, s.Primary
			}
			like := iconButton(c, "bar-like", likeLabel(t), heart, 36, color, ui.Transparent)
			a.heartBurst(c, like, t.ID, s.Primary)
			if like.Clicked() {
				a.like(t.ID)
			}
			// Beside the song, so that the timeline keeps its height.
			if a.lib.Settings().Look.Codec && width >= 1100 {
				a.codecChip(c, s)
			}
		})
		ui.Column(c.Key("middle")).Grow(1.35).Basis(0).MinWidth(300).MaxWidth(660).AlignItems(ui.Center).Gap(2).Children(func() {
			a.transport(c, s, 42, 10)
			a.seekBar(c, s, t, "bar-seek", s.Primary)
		})
		ui.Row(c.Key("end")).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(6).Children(func() {
			a.barEnd(c, s, width)
		})
	})
}

// barEnd is the right side of the floating player.
func (a *App) barEnd(c *ui.Context, s theme.Scheme, width float32) {
	settings := a.lib.Settings()
	asleep := !a.sleepUntil.IsZero() || a.sleepAfterSong
	phone := settings.RemoteWeb || settings.PhoneConnect
	lit := func(on bool) ui.Color {
		if on {
			return s.Primary
		}
		return s.OnSurface
	}
	// The slider needs room; the button and the wheel serve without it.
	if width >= 1240 {
		a.volumeControl(c, s, 100)
	} else {
		a.volumeControl(c, s, 0)
	}
	if iconButton(c, "bar-queue", "Up next", icons.Queue, 36, s.OnSurface, ui.Transparent).Clicked() {
		a.panelQueue = true
		a.openPlayer()
	}
	if width >= roomyBar {
		if iconButton(c, "bar-sound", "Sound and sleep timer", icons.Equalizer, 36, lit(asleep), ui.Transparent).Clicked() {
			a.openSound()
		}
		if iconButton(c, "bar-phone", "Control from your phone", phoneIcon, 36, lit(phone), ui.Transparent).Clicked() {
			a.openPhone()
		}
		if a.mini.open != nil && iconButton(c, "bar-mini", "Mini player", miniIcon, 36, s.OnSurface, ui.Transparent).Clicked() {
			a.mini.open()
		}
		if iconButton(c, "bar-expand", "Open the full player", icons.CornersOut, 36, s.OnSurface, ui.Transparent).Clicked() {
			a.openPlayer()
		}
		return
	}
	more := iconButton(c, "bar-more", "More controls", icons.DotsThree, 36, lit(asleep || phone), ui.Transparent)
	a.dropMenu(c, more, func(m *ui.Menu) {
		if a.outputs.list != nil {
			submenu(m, headphonesIcon, "Play on", a.outputMenu)
		}
		if menuEntry(m, icons.Equalizer, "Sound and sleep timer").Chosen() {
			a.openSound()
		}
		if menuEntry(m, iconDetails, "Playback details").Chosen() {
			a.details.open = true
		}
		if menuEntry(m, phoneIcon, "Control from your phone").Chosen() {
			a.openPhone()
		}
		if a.mini.open != nil && menuEntry(m, iconWindow, "Mini player").Chosen() {
			a.mini.open()
		}
		if menuEntry(m, icons.CornersOut, "Open the full player").Chosen() {
			a.openPlayer()
		}
	})
}

func (a *App) transport(c *ui.Context, s theme.Scheme, play float32, gap float32) {
	a.transportAs(c, s, play, gap, "")
}

func (a *App) transportAs(c *ui.Context, s theme.Scheme, play, gap float32, style string) {
	ui.Row(c.Key("transport")).Gap(gap).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		color := s.OnSurface.Alpha(0.75)
		if a.shuffle {
			color = s.Primary
		}
		shuffle := iconButton(c, "shuffle", "Shuffle", icons.Shuffle, play*0.82, color, ui.Transparent)
		a.spinning(c, shuffle, "shuffle")
		if shuffle.Clicked() {
			a.toggleShuffle()
			a.spin("shuffle")
		}
		icon, label := icons.PlayFill, "Play"
		if a.player.Playing() {
			icon, label = icons.PauseFill, "Pause"
		}
		if a.loading != 0 {
			icon, label = icons.X, "Stop loading"
		}
		if a.songOnItsWay() {
			icon = blankIcon
		}
		middle := func() {
			side := play * 0.9
			fill := ui.Transparent
			if style == "pill" {
				side, fill = play, s.OnSurface.Alpha(0.12)
			}
			previous := iconButton(c, "previous", "Previous", icons.SkipBackFill, side, s.OnSurface, fill)
			a.nudge(c, previous, -1)
			switch style {
			case "wheel":
				a.loadingOn(c, a.cookie(c, s, icon, label, play*1.12), play, s.Surface)
			default:
				b := iconButton(c, "play-pause", label, icon, play, s.Surface, s.OnSurface)
				a.loadingOn(c, b, play, s.Surface)
				if style == "pill" {
					b.Width(play * 1.35).Radius(14)
				}
				if b.Clicked() {
					a.toggle()
				}
			}
			next := iconButton(c, "next", "Next", icons.SkipForwardFill, side, s.OnSurface, fill)
			a.nudge(c, next, 1)
			if style == "pill" {
				previous.Width(play*1.2).Radius(theme.RadiusFull, 8, 8, theme.RadiusFull)
				next.Width(play*1.2).Radius(8, theme.RadiusFull, theme.RadiusFull, 8)
			}
			if previous.Clicked() {
				a.previous()
			}
			if next.Clicked() {
				a.next(false)
			}
		}
		if style == "pill" {
			ui.Row(c.Key("pill")).Gap(3).AlignItems(ui.Center).Children(middle)
		} else {
			middle()
		}
		repeatIcon, repeatLabel, repeatColor := icons.Repeat, "Repeat off", s.OnSurface.Alpha(0.75)
		switch a.repeat {
		case repeatAll:
			repeatLabel, repeatColor = "Repeat all", s.Primary
		case repeatOne:
			repeatIcon, repeatLabel, repeatColor = icons.RepeatOnce, "Repeat one", s.Primary
		}
		again := iconButton(c, "repeat", repeatLabel, repeatIcon, play*0.82, repeatColor, ui.Transparent)
		a.spinning(c, again, "repeat")
		if again.Clicked() {
			a.cycleRepeat()
			a.spin("repeat")
		}
	})
}

// seekBar is the timeline between its two times.
func (a *App) seekBar(c *ui.Context, s theme.Scheme, t library.Track, key string, color ui.Color) {
	position := a.position()
	ui.Row(c.Key(key + "-row")).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		shown := position
		if a.seek.active {
			shown = a.seek.value
		}
		line(c, clock(shown), 11.5, 700, s.OnSurface.Alpha(0.7)).Width(40).TextAlign(ui.End)
		ui.Box(c).Grow(1).Children(func() {
			value, released := a.seekSlider(c, s, a.lib.Settings().Look.Seek, key, t, &a.seek.value, position, &a.seek.active, color)
			if released {
				a.seekTo(value)
			}
		})
		line(c, lengthText(t.Seconds), 11.5, 700, s.OnSurface.Alpha(0.7)).Width(40)
	})
}

// wheelNotch is how far one notch of a mouse wheel scrolls.
const wheelNotch = 99

func (a *App) volumeControl(c *ui.Context, s theme.Scheme, width float32) {
	icon, label := icons.SpeakerHigh, "Mute"
	if a.muted || a.volume == 0 {
		icon, label = icons.SpeakerX, "Unmute"
	}
	// A notch is five in a hundred; a touchpad's small moves count for only as
	// much as they move.
	wheel := func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || ev.DY == 0 {
			return false
		}
		step := max(-0.1, min(0.1, -float64(ev.DY)/wheelNotch*0.05))
		a.setVolume(a.volume + step)
		c.Invalidate()
		return true
	}
	mute := iconButton(c, "mute", label, icon, 36, s.OnSurface, ui.Transparent)
	mute.HandleInput(wheel)
	if mute.Clicked() {
		a.toggleMute()
	}
	if width <= 0 {
		return
	}
	// Any slider of a fair size says where it is.
	numbered := width >= 90
	box := ui.Row(c.Key("volume-box")).AlignItems(ui.Center)
	box.HandleInput(wheel)
	box.Children(func() {
		current := a.volume
		if a.muted {
			current = 0
		}
		draft := ui.SliderBase(c.Key("volume"), &a.volumeDraft, 0, 1).Width(width).Height(32).PaddingX(8).Label("Volume")
		if !draft.Pressed() && !draft.Changed() {
			a.volumeDraft = current
		}
		if draft.Changed() {
			a.setVolume(a.volumeDraft)
		}
		shown := float32(a.volumeDraft)
		percent := itoa(int(a.volumeDraft*100+0.5)) + "%"
		if !numbered {
			draft.Tooltip("Volume " + percent)
		}
		hot := draft.Hovered() || draft.Pressed() || draft.FocusVisible()
		knob, thick := float32(5), float32(4)
		if hot {
			knob, thick = 8, 6
		}
		knob = draft.AnimateTo("knob", knob, ui.Snappy)
		thick = draft.AnimateTo("thick", thick, ui.Snappy)
		track := s.OnSurface.Alpha(0.18)
		draft.Draw(func(p *ui.Painter, r ui.Rect) {
			b := ui.Rect{X: r.X + 8, Y: r.Y + r.H/2 - thick/2, W: r.W - 16, H: thick}
			p.Fill(b, track, thick/2)
			p.Fill(ui.Rect{X: b.X, Y: b.Y, W: b.W * shown, H: thick}, s.OnSurface, thick/2)
			p.Fill(ui.Rect{X: b.X + b.W*shown - knob, Y: r.Y + r.H/2 - knob, W: 2 * knob, H: 2 * knob}, s.OnSurface, knob)
		})
		if numbered {
			line(c, percent, 12.5, 800, s.OnSurface.Alpha(0.75)).Width(40).TextAlign(ui.End)
		}
	})
}

func (a *App) openPlayer() {
	if t, ok := a.track(a.current); ok {
		a.loadLyrics(t)
	}
	a.now.open, a.now.closing, a.now.entered, a.now.risen = true, false, false, false
}

// stageCover is the large cover. It breathes with play and pause, slides over
// to the next song, and can be swiped to change songs.
func (a *App) stageCover(c *ui.Context, s theme.Scheme, t library.Track, sf surface, art float32) {
	look := a.lib.Settings().Look
	radius := float32(20)
	switch {
	case look.Corner < 0:
		radius = 0
	case look.Corner > 0:
		radius = float32(look.Corner)
	}
	holder := ui.Box(c.Key("stage-cover")).Size(art, art).Shrink(0).Cursor(ui.CursorGrab).Label("Cover; drag to change songs")
	// As on the phone, a paused song sits back.
	grow := float32(1)
	if !a.player.Playing() && art > 2*thumbSide {
		grow = 0.86
	}
	if art <= 2*thumbSide {
		radius = min(radius, 10)
	}
	if a.still(c) {
		grow = 1
	}
	k := holder.Spring("breathe", grow, ui.SpringOptions{Duration: 650 * time.Millisecond, Bounce: 0.32})
	if dx, _, ok := holder.Dragged(); ok {
		a.fx.drag += dx
	} else if !holder.Pressed() && a.fx.drag != 0 {
		switch {
		case a.fx.drag < -art*0.18:
			a.next(false)
		case a.fx.drag > art*0.18:
			a.previous()
		}
		a.fx.drag = 0
	}
	offset := a.fx.drag
	if !holder.Pressed() {
		offset = holder.AnimateTo("offset", a.fx.drag, ui.Snappy)
	} else {
		holder.Jump("offset", offset)
	}
	holder.Scale(k, k).Translate(offset, 0)
	if sf.style == "halo" {
		at := sf
		holder.Draw(func(p *ui.Painter, r ui.Rect) {
			a.halo(p, at, r, radius, a.fx.clock)
		})
	}
	// Forward, the new cover comes from the right; back, from the left.
	slide := art * 0.55 * float32(a.fx.turn)
	change := ui.ElementTransition{Duration: 420 * time.Millisecond, Ease: arrive, ExitDuration: 260 * time.Millisecond, ExitEase: leave,
		Enter: &ui.Motion{X: slide, Scale: 0.92}, Exit: &ui.Motion{X: -slide, Scale: 0.92}}
	if a.still(c) {
		change.Duration, change.ExitDuration = -1, -1
	}
	holder.ChildExit(ui.Motion{X: -slide, Scale: 0.92}).Children(func() {
		ui.Box(c.Key(t.ID)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Transition(change).Children(func() {
			a.cover(c, t, art, art, radius, 640).Shadow(0, 24, 60, 0, black.Alpha(0.5))
		})
	})
}

// cookie is the play button with a scalloped edge that turns while the music
// plays and smooths into a circle when it stops.
func (a *App) cookie(c *ui.Context, s theme.Scheme, icon *ui.SVG, label string, size float32) ui.Element {
	b := ui.ButtonBase(c.Key("play-pause")).Size(size, size).Center().Shrink(0).Cursor(ui.CursorPointer).Label(label).Tooltip(label)
	pressed(b, 0.9)
	wavy := float32(0)
	if a.player.Playing() {
		wavy = 1
	}
	depth := b.Spring("wavy", wavy, ui.SpringOptions{Duration: 400 * time.Millisecond})
	move := a.player.Playing() && !a.still(c)
	fill := state(b, s.OnSurface, s.Surface)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		turn := 0.0
		if move {
			p.AnimationFrameRate(30)
			turn = float64(time.Now().UnixMilli()%12000) / 12000 * 2 * math.Pi
		}
		var path ui.Path
		radius := float64(r.W) / 2
		for i := range 145 {
			angle := float64(i) / 144 * 2 * math.Pi
			d := radius * (1 - float64(depth)*0.055*(1-math.Cos(angle*9)))
			x := r.X + r.W/2 + float32(d*math.Cos(angle+turn))
			y := r.Y + r.H/2 + float32(d*math.Sin(angle+turn))
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close()
		p.FillPath(&path, fill)
	})
	b.Children(func() { glyph(c, icon, size*0.42, s.Surface) })
	if b.Clicked() {
		a.toggle()
	}
	return b
}
