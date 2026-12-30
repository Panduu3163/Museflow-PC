package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// The full player, kept quiet: the cover with the song and its controls in
// one centred column, the words or the queue beside it on the same ground,
// and a choice of showing both or only one.

const (
	viewSplit = iota
	viewCover
	viewWords
)

// choice is one place of a segmented control.
type choice struct {
	label, shown string
	icon         *ui.SVG
}

// segments is a row of choices with the chosen one filled; the fill slides and
// stretches to the next one.
func (a *App) segments(c *ui.Context, s theme.Scheme, key string, choices []choice, chosen int) (picked int) {
	picked = chosen
	row := ui.Row(c.Key(key)).Padding(3).Gap(2).Radius(theme.RadiusFull).Background(s.OnSurface.Alpha(0.07)).Shrink(0)
	var left, wide float32
	row.Children(func() {
		for i, o := range choices {
			b := ui.ButtonBase(c.Key(o.label)).Row().Height(32).MinWidth(38).PaddingX(14).Radius(theme.RadiusFull).
				Center().Gap(6).Cursor(ui.CursorPointer).Label(o.label)
			if o.shown == "" {
				b.PaddingX(8).Tooltip(o.label)
			}
			on := i == chosen
			fill, ink := state(b, ui.Transparent, s.OnSurface), s.OnSurface.Alpha(0.66)
			if on {
				ink = s.OnSurface
				// Where it was last drawn; until that is known, it is filled itself.
				if at := b.LayoutBounds(); at.W > 0 {
					left, wide = at.X-row.LayoutBounds().X, at.W
					fill = ui.Transparent
				} else {
					fill = s.OnSurface.Alpha(0.18)
					c.Invalidate()
				}
			}
			b.Background(fill)
			ink = b.AnimateColor("ink", ink, ui.Animation{Duration: 260 * time.Millisecond, NonMotion: true})
			b.Children(func() {
				if o.icon != nil {
					ui.Icon(c, o.icon).FontSize(17).TextColor(ink)
				}
				if o.shown != "" {
					line(c, o.shown, 13, 800, ink)
				}
			})
			if b.Clicked() {
				picked = i
			}
		}
	})
	// The fill is painted under the names, so that it passes behind them.
	if wide > 0 {
		x, w := left, wide
		if !a.still(c) {
			glide := ui.Animation{Duration: 380 * time.Millisecond, Ease: settle}
			x, w = row.AnimateTo("slide", left, glide), row.AnimateTo("stretch", wide, glide)
		}
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + x, Y: r.Y + 3, W: w, H: r.H - 6}, s.OnSurface.Alpha(0.18), (r.H-6)/2)
		})
	}
	return picked
}

func (a *App) toggleFullScreen() {
	a.fx.fullScreen = !a.fx.fullScreen
	if a.win != nil {
		a.win.SetFullScreen(a.fx.fullScreen)
	}
}

// The Android app's Apple Music player curves (AppleNowPlaying): changes of
// view settle gently, 520 ms one way and 420 back.
var settle = ui.CubicBezier(0.2, 0, 0, 1)

const (
	morphIn     = 520 * time.Millisecond
	morphOut    = 420 * time.Millisecond
	thumbSide   = 60
	playerPad   = 56
	controlsFor = 4 * time.Second // how long the controls stay over the lyrics
	underCover  = 280             // the song, the seek bar, the buttons and room below them
)

// stage is where everything in the full player belongs for one view.
type stage struct {
	artX, artY, art         float32
	panelX, panelY, panelW  float32
	panelBottom, panelShown float32
	morph                   float32 // 0 with a large cover, 1 with lyrics only
}

func stageFor(view int, width, height float32, controls bool) stage {
	var st stage
	column := (width - 2*playerPad - playerPad) / 2
	switch view {
	case viewCover:
		st.art = max(170, min(height-underCover-8, width*0.62, 640))
		st.artX = (width - st.art) / 2
		st.panelX, st.panelW = width, column
		st.panelBottom = 16
	case viewWords:
		st.art, st.artX, st.artY = thumbSide, playerPad, 4
		st.panelX, st.panelY, st.panelW = playerPad, thumbSide+16, width-2*playerPad
		st.panelShown, st.morph = 1, 1
		st.panelBottom = 16
		if controls {
			st.panelBottom = 140
		}
		return st
	default:
		st.art = max(170, min(height-underCover-8, column, 520))
		st.artX = playerPad + (column-st.art)/2
		st.panelX, st.panelW, st.panelShown = playerPad+column+playerPad, column, 1
		st.panelBottom = 16
	}
	st.artY = max(0, (height-st.art-underCover)/2)
	return st
}

// nowPlaying rises over the app.
func (a *App) nowPlaying(c *ui.Context, s theme.Scheme) {
	t, ok := a.track(a.current)
	if !ok {
		a.now.open = false
		return
	}
	width, height := c.Size()
	panel := ui.Column(c.Key("now")).Absolute().Left(0).Right(0).Background(s.Background)
	// It rises from the bottom and falls back, on a spring.
	if !a.now.entered {
		panel.Jump("rise", height)
		a.now.entered = true
	}
	target := float32(0)
	if a.now.closing {
		target = height
	}
	lift := panel.Spring("rise", target, ui.SpringOptions{Duration: 420 * time.Millisecond})
	panel.Top(lift).Bottom(-lift)
	if risen := lift < 1 && !a.now.closing; risen != a.now.risen {
		a.now.risen = risen
		c.Invalidate()
	}
	if a.now.closing && lift >= height-2 {
		a.now.open, a.now.closing = false, false
		return
	}
	look := a.lib.Settings().Look
	sf := a.newSurface(c, s, panel, t, look.Player, false)
	panel.Draw(func(p *ui.Painter, r ui.Rect) { a.paint(p, r, sf) })

	// A narrow window has room for one side at a time.
	view := a.fx.view
	if view == viewSplit && width < 1000 {
		view = viewCover
	}
	if view != a.fx.shownView {
		a.fx.shownView, a.fx.moved = view, time.Now()
	}
	top := c.TitleBar().Height + 58
	panel.Children(func() {
		a.playerTop(c, s, width)
		a.playerStage(c, s, t, sf, view, width, height-top)
	})
}

// playerStage places the cover, the controls and the lyrics, and moves them
// from one view's places to the next's: one cover travels between them.
func (a *App) playerStage(c *ui.Context, s theme.Scheme, t library.Track, sf surface, view int, width, height float32) {
	body := ui.Box(c.Key("player-stage")).Grow(1).MinHeight(0)
	// Over the lyrics the controls step aside while nothing is moved.
	if x, y, over := body.PointerPosition(); over && (x != a.fx.pointerX || y != a.fx.pointerY) {
		a.fx.pointerX, a.fx.pointerY, a.fx.moved = x, y, time.Now()
	}
	controls := true
	if view == viewWords && a.player.Playing() {
		if left := controlsFor - time.Since(a.fx.moved); left > 0 {
			c.After(left)
		} else {
			controls = false
		}
	}
	to := stageFor(view, width, height, controls)
	motion := ui.Animation{Duration: morphOut, Ease: settle}
	if view != viewSplit {
		motion.Duration = morphIn
	}
	still := a.still(c)
	move := func(key string, target float32) float32 {
		if still {
			return target
		}
		return body.AnimateTo(key, target, motion)
	}
	st := stage{artX: move("art-x", to.artX), artY: move("art-y", to.artY), art: move("art", to.art),
		panelX: move("panel-x", to.panelX), panelY: move("panel-y", to.panelY), panelW: move("panel-w", to.panelW),
		panelBottom: move("panel-bottom", to.panelBottom), panelShown: move("panel-shown", to.panelShown), morph: move("morph", to.morph)}
	held := move("controls", boolTo(controls))

	body.Children(func() {
		if st.panelShown > 0.01 {
			ui.Column(c.Key("panel-place")).Absolute().Left(st.panelX).Top(st.panelY).Width(max(0, st.panelW)).
				Height(max(0, height-st.panelY-st.panelBottom)).Opacity(min(1, st.panelShown)).AlignItems(ui.Stretch).Children(func() {
				a.sidePanel(c, s, view == viewWords)
			})
		}
		// The song and controls under a large cover leave as it sets off.
		if under := 1 - st.morph*2; under > 0.01 {
			wide := max(min(st.art, 560), 420)
			ui.Column(c.Key("under-cover")).Absolute().Left(st.artX + st.art/2 - wide/2).Top(st.artY + st.art + 14).Width(wide).
				Gap(12).AlignItems(ui.Center).Opacity(under).Children(func() {
				// Four rows: the song and what can be done with it, where it
				// is, the transport, and the sound.
				a.stageTitles(c, s, t, wide)
				ui.Box(c).Width(wide).Children(func() { a.seekStacked(c, s, t, "player-seek", s.OnSurface) })
				a.transportAs(c, s, 60, 18, a.lib.Settings().Look.Transport)
				a.playerFoot(c, s, wide)
			})
		}
		// The one cover, travelling between its places.
		ui.Box(c.Key("cover-place")).Absolute().Left(st.artX).Top(st.artY).Size(st.art, st.art).Children(func() {
			a.stageCover(c, s, t, sf, st.art)
		})
		// The small header arrives as the cover lands.
		if arrived := (st.morph - 0.68) / 0.32; arrived > 0 {
			arrived = min(1, arrived)
			back := ui.ButtonBase(c.Key("back-to-cover")).Absolute().Left(st.artX).Top(st.artY).Size(st.art, st.art).
				Cursor(ui.CursorPointer).Label("Back to the cover").Tooltip("Back to the cover")
			if back.Clicked() {
				a.fx.view = viewSplit
			}
			ui.Row(c.Key("small-title")).Absolute().Left(playerPad + thumbSide + 16).Top(4).Right(playerPad).Height(thumbSide).
				Gap(12).AlignItems(ui.Center).Opacity(arrived).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
					a.sliding(c, "small-name", t.Title, 18, 800, s.OnSurface, false)
					line(c, t.Artist, 13.5, 600, s.OnSurface.Alpha(0.66))
				})
				heart, color := icons.Heart, s.OnSurface.Alpha(0.8)
				if t.Liked {
					heart, color = icons.HeartFill, s.Primary
				}
				if iconButton(c, "small-like", likeLabel(t), heart, 40, color, ui.Transparent).Clicked() {
					a.like(t.ID)
				}
				a.playerMore(c, s, "small-more", t)
			})
			if held > 0.02 {
				wide := min(620, width-2*playerPad)
				ui.Column(c.Key("lyric-controls")).Absolute().Left((width-wide)/2).Bottom(14).Width(wide).Gap(6).
					AlignItems(ui.Center).Opacity(arrived*held).Translate(0, 18*(1-held)).Children(func() {
					ui.Box(c).Width(wide).Children(func() { a.seekStacked(c, s, t, "lyric-seek", s.OnSurface) })
					a.transportAs(c, s, 52, 14, a.lib.Settings().Look.Transport)
				})
			}
		}
	})
}

// playerTop is the close button and one group of view buttons, set below the
// window's own buttons rather than squeezed beside them.
func (a *App) playerTop(c *ui.Context, s theme.Scheme, width float32) {
	bar := c.TitleBar()
	ui.Row(c.Key("player-top")).Height(bar.Height+58).Shrink(0).Padding(bar.Height+6, 24, 4, 24).
		AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {
		if iconButton(c, "close-player", "Close the player", icons.CaretDown, 40, s.OnSurface, s.OnSurface.Alpha(0.08)).Clicked() {
			a.now.closing = true
			if a.fx.fullScreen {
				a.toggleFullScreen()
			}
		}
		line(c, "NOW PLAYING", 11.5, 800, s.OnSurface.Alpha(0.55)).LetterSpacing(2).PaddingLeft(6)
		ui.Spacer(c)
		ui.Row(c.Key("view-tools")).Padding(4).Gap(2).AlignItems(ui.Center).Radius(theme.RadiusFull).
			Background(s.OnSurface.Alpha(0.08)).Shrink(0).Children(func() {
			for view, choice := range []struct {
				label string
				icon  *ui.SVG
			}{{"Split view", icons.SquaresFour}, {"Cover only", icons.MusicNote}, {"Lyrics only", icons.MicrophoneStage}} {
				if view == viewSplit && width < 1000 {
					continue
				}
				fill, ink := ui.Transparent, s.OnSurface.Alpha(0.7)
				if a.fx.view == view || view == viewCover && a.fx.view == viewSplit && width < 1000 {
					fill, ink = s.OnSurface.Alpha(0.18), s.OnSurface
				}
				if iconButton(c, "view-"+choice.label, choice.label, choice.icon, 36, ink, fill).Clicked() {
					a.fx.view = view
				}
			}
			ui.Box(c).Width(1).Height(20).Margin(0, 6).Background(s.OnSurface.Alpha(0.16))
			if iconButton(c, "player-ambient", "Ambient mode", icons.MoonStars, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.openAmbient()
			}
			label := "Full screen"
			if a.fx.fullScreen {
				label = "Leave full screen"
			}
			if iconButton(c, "player-full", label, icons.CornersOut, 36, s.OnSurface, ui.Transparent).Clicked() {
				a.toggleFullScreen()
			}
		})
	})
}

// playerMore is the song's menu in the full player.
func (a *App) playerMore(c *ui.Context, s theme.Scheme, key string, t library.Track) {
	a.dropMenu(c, iconButton(c, key, "More for "+t.Title, icons.DotsThree, 38, s.OnSurface, ui.Transparent), a.headedSongMenu(c, t))
}

// seekStacked is the timeline with its times under it, and between them the
// codec when that is shown, so that it takes no room of its own.
func (a *App) seekStacked(c *ui.Context, s theme.Scheme, t library.Track, key string, color ui.Color) {
	position := a.position()
	look := a.lib.Settings().Look
	ui.Column(c.Key(key + "-stack")).FillWidth().Gap(0).Children(func() {
		ui.Box(c).FillWidth().Children(func() {
			value, released := a.seekSlider(c, s, look.Seek, key, t, &a.seek.value, position, &a.seek.active, color)
			if released {
				a.seekTo(value)
			}
		})
		shown := position
		if a.seek.active {
			shown = a.seek.value
		}
		ui.Row(c).Height(20).PaddingX(2).AlignItems(ui.Center).Children(func() {
			line(c, clock(shown), 11.5, 700, s.OnSurface.Alpha(0.7)).Width(64)
			ui.Row(c).Grow(1).Justify(ui.Center).Children(func() {
				if look.Codec {
					a.codecChip(c, s)
				}
			})
			line(c, lengthText(t.Seconds), 11.5, 700, s.OnSurface.Alpha(0.7)).Width(64).TextAlign(ui.End)
		})
	})
}

// codecChip names the audio playing, where that is known.
func (a *App) codecChip(c *ui.Context, s theme.Scheme) {
	if codec := a.codec(); codec != "" {
		line(c, codec, 10.5, 800, s.OnSurface.Alpha(0.7)).Shrink(0).LetterSpacing(0.3).Padding(2, 9, 2, 9).
			Radius(theme.RadiusFull).Background(s.OnSurface.Alpha(0.09))
	}
}

// stageTitles are the song's name and artist, which lift away as it changes,
// and beside them what can be done with the song.
func (a *App) stageTitles(c *ui.Context, s theme.Scheme, t library.Track, width float32) {
	change := ui.ElementTransition{Duration: 320 * time.Millisecond, Ease: arrive, ExitDuration: 140 * time.Millisecond, ExitEase: leave,
		Enter: &ui.Motion{Y: 14}, Exit: &ui.Motion{Y: -14}}
	if a.still(c) {
		change.Duration, change.ExitDuration = -1, -1
	}
	ui.Row(c.Key("song-row")).Width(width).Height(58).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Box(c.Key("titles")).Grow(1).Basis(0).MinWidth(0).Height(58).Children(func() {
			ui.Column(c.Key(t.ID)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Gap(3).Justify(ui.Center).AlignItems(ui.Start).Transition(change).Children(func() {
				a.sliding(c, "player-name", t.Title, 22, 800, s.OnSurface, false)
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					a.artistLinks(c, "player-artist", t, 14.5, s.OnSurface.Alpha(0.66), s.OnSurface, 2)
					switch {
					case a.loading == t.ID:
						line(c, "· Loading…", 13, 700, s.Primary)
					case t.Video != "" && t.File != "":
						line(c, "· Downloaded", 13, 700, s.Primary).Tooltip("Plays without internet")
					case t.Album != "" && t.Album != "Unknown album" && !strings.EqualFold(t.Album, t.Title):
						line(c, "· "+t.Album, 14, 600, s.OnSurface.Alpha(0.5)).Shrink(1).MinWidth(0)
					}
				})
			})
		})
		a.songPill(c, s, t)
	})
}

// songPill is the grouped row beside the title, as on the phone: dislike,
// download, like and the song's menu.
func (a *App) songPill(c *ui.Context, s theme.Scheme, t library.Track) {
	quiet := s.OnSurface.Alpha(0.8)
	ui.Row(c.Key("song-pill")).Padding(3).Gap(2).Shrink(0).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.OnSurface.Alpha(0.08)).Children(func() {
		label, ink := "Dislike", quiet
		if a.disliked(t) {
			label, ink = "Remove dislike", s.Primary
		}
		if iconButton(c, "player-dislike", label, iconDislike, 38, ink, ui.Transparent).Clicked() {
			a.dislike(t.ID)
		}
		if t.Video != "" && (a.web() || t.File != "") {
			a.downloadButton(c, s, "player-download", t, 38)
		}
		heart, color := icons.Heart, quiet
		if t.Liked {
			heart, color = icons.HeartFill, s.Primary
		}
		like := iconButton(c, "player-like", likeLabel(t), heart, 38, color, ui.Transparent)
		a.heartBurst(c, like, t.ID, s.Primary)
		if like.Clicked() {
			a.like(t.ID)
		}
		a.playerMore(c, s, "player-more", t)
	})
}

// playerFoot is the sound: how loud, where to, and how it is shaped.
func (a *App) playerFoot(c *ui.Context, s theme.Scheme, wide float32) {
	ui.Row(c.Key("player-foot")).Width(wide).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		slider := max(140, min(340, wide-200))
		ui.Row(c.Key("volume-pill")).Height(44).Padding(0, 14, 0, 4).Radius(theme.RadiusFull).Background(s.OnSurface.Alpha(0.07)).
			AlignItems(ui.Center).Children(func() { a.volumeControl(c, s, slider) })
		ui.Row(c.Key("sound-pill")).Height(44).Padding(0, 4, 0, 4).Gap(2).Shrink(0).AlignItems(ui.Center).Radius(theme.RadiusFull).
			Background(s.OnSurface.Alpha(0.07)).Children(func() {
			a.outputButton(c, s)
			ink := s.OnSurface.Alpha(0.8)
			if !a.sleepUntil.IsZero() || a.sleepAfterSong {
				ink = s.Primary
			}
			if iconButton(c, "player-sound", "Sound and sleep timer", icons.Equalizer, 38, ink, ui.Transparent).Clicked() {
				a.openSound()
			}
		})
	})
}

// sidePanel shows the words of the song, or what plays after it, on the same
// ground as the rest.
func (a *App) sidePanel(c *ui.Context, s theme.Scheme, alone bool) {
	ui.Column(c.Key("side")).Grow(1).MinHeight(0).Gap(6).AlignItems(ui.Stretch).Children(func() {
		chosen := 0
		if a.panelQueue {
			chosen = 1
		}
		if !alone {
			ui.Row(c.Key("side-tabs")).Justify(ui.Center).Children(func() {
				picked := a.segments(c, s, "panel", []choice{{"Lyrics", "Lyrics", nil}, {"Up next", "Up next", nil}}, chosen)
				if picked != chosen {
					a.panelQueue, a.lyricsNow.line = picked == 1, -1
				}
			})
		}
		// Lyrics lie to the left of Up next, as their names do: each comes from
		// its own side and goes back to it.
		shown := chosen
		if alone {
			shown = 0
		}
		way := float32(1)
		if shown == 0 {
			way = -1
		}
		change := ui.ElementTransition{Duration: 420 * time.Millisecond, Ease: arrive, ExitDuration: 220 * time.Millisecond, ExitEase: leave,
			Enter: &ui.Motion{X: 64 * way, Blur: 8}, Exit: &ui.Motion{X: 64 * way, Blur: 8}}
		if a.still(c) {
			change.Duration, change.ExitDuration = -1, -1
		}
		ui.Box(c.Key("side-body")).Grow(1).MinHeight(0).Clip().Children(func() {
			ui.Column(c.Key(shown)).Absolute().Left(0).Top(0).Right(0).Bottom(0).AlignItems(ui.Stretch).Transition(change).Children(func() {
				if a.panelQueue && !alone {
					a.upNext(c, s)
				} else {
					a.lyricsView(c, s)
				}
			})
		})
	})
}
