package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// Ambient mode is the quiet screen: the time, the cover and the song over
// slowly moving colour. The controls and the pointer leave when the mouse rests
// and come back when it moves; the wheel turns the volume anywhere.

// restAfter is how long the controls stay once the mouse stops.
const restAfter = 3500 * time.Millisecond

func (a *App) openAmbient() {
	a.fx.ambient, a.fx.stirred = true, time.Now()
	if t, ok := a.track(a.current); ok {
		a.loadLyrics(t)
	}
}

// keepScreenOn holds the display awake, or lets it sleep again.
func (a *App) keepScreenOn(on bool) {
	switch {
	case on && a.fx.release == nil && a.keepAwake != nil:
		a.fx.release = a.keepAwake("Showing the song playing")
	case !on && a.fx.release != nil:
		a.fx.release()
		a.fx.release = nil
	}
}

func (a *App) ambientView(c *ui.Context, s theme.Scheme) {
	t, ok := a.track(a.current)
	if !ok {
		a.fx.ambient = false
		return
	}
	// Ambient is always dark, whatever the theme.
	dark := a.darkScheme()
	width, height := c.Size()
	// The screen swells in slowly and settles back out.
	change := ui.ElementTransition{Duration: 640 * time.Millisecond, Ease: arrive, ExitDuration: 280 * time.Millisecond,
		Enter: &ui.Motion{Scale: 1.08}, Exit: &ui.Motion{Scale: 1.06}}
	if a.still(c) {
		change.Duration, change.ExitDuration = -1, -1
	}
	screen := ui.Column(c.Key("ambient")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(black).Center().Transition(change)
	style := a.lib.Settings().Look.Player
	if !moving(style) {
		style = "glow"
	}
	sf := a.newSurface(c, dark, screen, t, style, false)
	screen.Draw(func(p *ui.Painter, r ui.Rect) {
		a.paint(p, r, sf)
		p.Fill(r, black.Alpha(0.3), 0)
		p.After(time.Second)
	})

	now := time.Now()
	if x, y, over := screen.PointerPosition(); over && (x != a.fx.pointer[0] || y != a.fx.pointer[1]) {
		a.fx.pointer, a.fx.stirred = [2]float32{x, y}, now
	}
	screen.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || ev.DY == 0 {
			return false
		}
		a.setVolume(a.volume + max(-0.1, min(0.1, -float64(ev.DY)/wheelNotch*0.05)))
		a.fx.stirred = time.Now()
		c.Invalidate()
		return true
	})
	// Paused, or while something is being dragged, the controls stay.
	rest := restAfter - now.Sub(a.fx.stirred)
	shown := rest > 0 || !a.player.Playing() || a.seek.active
	if shown && rest > 0 {
		c.After(rest + 20*time.Millisecond)
	}
	if !shown {
		screen.Cursor(ui.CursorNone)
	}
	want := float32(0)
	if shown {
		want = 1
	}
	fade := screen.AnimateTo("fade", want, ui.Animation{Duration: 450 * time.Millisecond, NonMotion: true})

	// Wide windows put the cover beside the words; narrow ones above them.
	wide := width >= height*1.25
	// The picture settles into the room the controls leave.
	screen.Padding(c.TitleBar().Height+20, 32, 40+110*fade, 32)
	// The words are looked for here too, not only when the player shows them.
	a.loadLyrics(t)
	if a.loading == 0 {
		a.findLyrics(t)
	}
	sung := a.lyricsNow.lyrics.Synced
	screen.Children(func() {
		// A slow drift keeps a still picture from burning into the screen.
		turn := float64(now.Unix()%600) / 600 * 2 * math.Pi
		drift := func(el ui.Element) {
			if !a.still(c) {
				el.Translate(float32(math.Sin(turn))*6, float32(math.Cos(turn))*4)
			}
		}
		if wide {
			art := max(200, min(height*0.6, width*0.36))
			column := max(280, min(600, width-art-150))
			drift(ui.Row(c.Key("ambient-wide")).Gap(64).AlignItems(ui.Center).Children(func() {
				a.cover(c, t, art, art, 28, 800).Shadow(0, 30, 90, 0, black.Alpha(0.6))
				words := ui.Column(c.Key("ambient-words")).MaxWidth(column).Gap(6).AlignItems(ui.Start)
				// With no words to hold, the column is as wide as what it says,
				// so the pair stays in the middle.
				if sung {
					words.Width(column)
				}
				words.Children(func() {
					a.ambientWords(c, dark, t, column, max(80, min(190, height*0.2)), ui.Start)
				})
			}))
		} else {
			art := max(160, min(height*0.3, width*0.5))
			column := width - 80
			drift(ui.Column(c.Key("ambient-tall")).Gap(6).AlignItems(ui.Center).Children(func() {
				a.cover(c, t, art, art, 24, 640).Shadow(0, 24, 70, 0, black.Alpha(0.55))
				ui.Box(c).Height(10)
				a.ambientWords(c, dark, t, column, max(64, min(120, height*0.11)), ui.Center)
			}))
		}

		top := ui.Row(c.Key("ambient-top")).Absolute().Top(c.TitleBar().Height + 8).Right(18).Gap(8).Opacity(fade)
		top.Children(func() {
			label := "Full screen"
			if a.fx.fullScreen {
				label = "Leave full screen"
			}
			if iconButton(c, "ambient-full", label, icons.CornersOut, 40, dark.OnSurface, dark.OnSurface.Alpha(0.1)).Clicked() {
				a.toggleFullScreen()
			}
			if iconButton(c, "ambient-close", "Leave ambient mode", icons.X, 40, dark.OnSurface, dark.OnSurface.Alpha(0.1)).Clicked() {
				a.fx.ambient = false
			}
		})

		ui.Column(c.Key("ambient-foot")).Absolute().Left(0).Right(0).Bottom(22).AlignItems(ui.Center).Opacity(fade).Children(func() {
			bar := min(940, width-48)
			ui.Column(c).Width(bar).Gap(6).Padding(12, 18, 12, 18).Radius(theme.RadiusLarge).Background(black.Alpha(0.34)).AlignItems(ui.Stretch).Children(func() {
				a.seekBar(c, dark, t, "ambient-seek", dark.Primary)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					// Equal sides keep the play button in the middle.
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Children(func() {
						heart, color := icons.Heart, dark.OnSurface
						if t.Liked {
							heart, color = icons.HeartFill, dark.Primary
						}
						like := iconButton(c, "ambient-like", likeLabel(t), heart, 40, color, ui.Transparent)
						a.heartBurst(c, like, t.ID, dark.Primary)
						if like.Clicked() {
							a.like(t.ID)
						}
					})
					a.transport(c, dark, 48, 14)
					ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
						// The slider gives way before the play buttons do.
						a.volumeControl(c, dark, max(0, min(150, (bar-36-300)/2-90)))
					})
				})
			})
		})
	})
}

// ambientWords are the time, the song and the line being sung.
func (a *App) ambientWords(c *ui.Context, dark theme.Scheme, t library.Track, width, clockSize float32, align ui.Align) {
	now := time.Now()
	ui.Text(c, now.Format("15:04")).Font(fontPoster).FontSize(clockSize).LineHeight(0.96).TextColor(dark.OnSurface)
	line(c, now.Format("Monday, 2 January"), 16, 700, dark.OnSurface.Alpha(0.65))
	ui.Box(c).Height(18)
	a.sliding(c, "ambient-name", t.Title, 30, 800, dark.OnSurface, align == ui.Center).MaxWidth(width)
	ui.Box(c).MaxWidth(width).Children(func() {
		a.artistLinks(c, "ambient-artist", t, 16, dark.OnSurface.Alpha(0.7), dark.OnSurface, 0)
	})

	words := a.lyricsNow.lyrics
	if !words.Synced {
		return
	}
	roman, more := a.lyricUnder(words)
	hidden := a.lib.Settings().Under.Hidden
	i := words.At(a.position() + 0.15)
	// A fixed height, so nothing above moves as lines come and go.
	ui.Column(c.Key("ambient-lyrics")).Width(width).Height(150).Padding(16, 0, 0, 0).Gap(4).AlignItems(align).Clip().Children(func() {
		if i >= 0 && words.Lines[i].Text != "" {
			ui.Column(c.Key(i)).AlignItems(align).Gap(4).Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Y: 10}}).Children(func() {
				if sung := words.Lines[i].Words; len(sung) > 0 && !a.still(c) {
					ui.RichText(c, sweep(sung, a.position()+0.05, 24, dark.OnSurface.Alpha(0.35), dark.OnSurface, ui.Color{}, dark.OnSurface)...).
						TextAlign(align).LineHeight(1.25).MaxWidth(width).MaxLines(2)
					if a.player.Playing() {
						c.After(33 * time.Millisecond)
					}
				} else {
					text(c, words.Lines[i].Text, 24, 800, dark.OnSurface).TextAlign(align).LineHeight(1.25).MaxWidth(width).MaxLines(2)
				}
				if hidden {
					return
				}
				for _, under := range []string{at(roman, i), at(more, i)} {
					if under != "" {
						text(c, under, 16, 600, dark.OnSurface.Alpha(0.72)).TextAlign(align).MaxWidth(width).MaxLines(2)
					}
				}
			})
		}
		if i+1 < len(words.Lines) && words.Lines[i+1].Text != "" {
			line(c, words.Lines[i+1].Text, 17, 700, dark.OnSurface.Alpha(0.35)).MaxWidth(width)
		}
	})
	if a.player.Playing() {
		c.After(200 * time.Millisecond)
	}
}
