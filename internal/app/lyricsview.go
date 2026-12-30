package app

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"museflow/internal/lyrics"
	"museflow/internal/theme"
)

// Lyrics set as Echo Music sets them: large and heavy, flush left, the line
// being sung white with a soft glow and filling word by word, the others
// smaller and fainter the further they are from it. Lines fade out at the top
// and bottom of the view, and a long break shows three dots filling.

// lyricLook is how faint and how large a line away steps from the sung one
// is (Echo's values).
func lyricLook(away int) (opacity, size float32) {
	if away == 0 {
		return 1, 1
	}
	far := float32(away - 1)
	return max(0.18, 0.40-0.08*far), max(0.88, 0.95-0.025*far)
}

// A break at least this long is marked as instrumental.
const interlude = 7.0

// edgeFade is how near the top or bottom of the view a line starts to fade.
const edgeFade = 72

// sungFor is how long a line takes to sing: until the next one, but not
// through a long break after it.
func sungFor(lines []lyrics.Line, i int) float64 {
	// Timed words say when the line is over.
	if words := lines[i].Words; len(words) > 0 {
		if end := words[len(words)-1].End - lines[i].At; end > 0 {
			return end
		}
	}
	guess := max(1.6, float64(utf8.RuneCountInString(lines[i].Text))*0.09+0.6)
	if i+1 < len(lines) {
		if gap := lines[i+1].At - lines[i].At; gap > 0 {
			if gap < interlude {
				return min(gap, max(guess, gap*0.85))
			}
			return min(gap, guess)
		}
	}
	return guess
}

// wipe colours a line's words as progress, from 0 to 1, passes through it.
// The words reached are lit, and the one being reached glows.
func wipe(text string, size, progress float32, dim, bright, glow ui.Color) []ui.Span {
	words := strings.SplitAfter(text, " ")
	total := float32(max(1, utf8.RuneCountInString(text)))
	at := float32(0)
	spans := make([]ui.Span, 0, len(words))
	for _, w := range words {
		n := float32(utf8.RuneCountInString(w))
		// The edge is soft: a word brightens as the light crosses it.
		lit := max(0, min(1, (progress*(total+3)-at)/(n+1)))
		span := ui.Span{Text: w, Size: size, Weight: 800, Color: dim.Mix(bright, lit)}
		if lit > 0 && glow.A > 0 {
			span.Shadow = ui.NewTextShadow(0, 0, 14, glow.Alpha(float32(glow.A)/255*lit))
		}
		spans = append(spans, span)
		at += n
	}
	return spans
}

// A word held this long is a long note, and glows.
const longNote = 1.0

func smooth(t float32) float32 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}

// byLetters says whether a word can be lit a letter at a time: only where
// letters neither join nor change places.
func byLetters(word string) bool {
	for _, r := range word {
		if r >= 0x0590 && (r < 0x2000 || r > 0x206F) {
			return false
		}
	}
	return true
}

// longGlow is how bright the glow of a long note is, 0 to 1: it swells as the
// note is held and dies with it.
func longGlow(w lyrics.Word, position float64) float32 {
	if w.End-w.At < longNote || position < w.At || position >= w.End {
		return 0
	}
	return smooth(float32(min((position-w.At)/0.45, (w.End-position)/0.3)))
}

// sweep colours timed words at a moment: those sung are lit, the one being
// sung fills from its first letter to its last with a soft edge, and a long
// note swells with light.
func sweep(words []lyrics.Word, position float64, size float32, dim, bright, glow, long ui.Color) []ui.Span {
	spans := make([]ui.Span, 0, len(words))
	add := func(text string, lit float32, halo ui.Color, blur float32) {
		span := ui.Span{Text: text, Size: size, Weight: 800, Color: dim.Mix(bright, lit)}
		if halo.A > 0 {
			span.Shadow = ui.NewTextShadow(0, 0, blur, halo)
		}
		spans = append(spans, span)
	}
	soft := func(lit float32) ui.Color {
		if lit <= 0 || glow.A == 0 {
			return ui.Color{}
		}
		return glow.Alpha(float32(glow.A) / 255 * lit)
	}
	for _, w := range words {
		done := float32(max(0, min(1, (position-w.At)/max(0.001, w.End-w.At))))
		halo := long.Alpha(0.85 * longGlow(w, position))
		blur := size * (0.25 + 0.45*longGlow(w, position))
		held := halo.A > 0
		switch {
		case position >= w.End:
			add(w.Text, 1, soft(1), 14)
		case position < w.At:
			add(w.Text, 0, ui.Color{}, 0)
		case !byLetters(w.Text):
			// The whole word comes up quickly, so it never looks late.
			lit := smooth(float32((position - w.At) / max(0.001, min(0.3, w.End-w.At))))
			if held {
				add(w.Text, lit, halo, blur)
			} else {
				add(w.Text, lit, soft(lit), 14)
			}
		default:
			letters := []rune(strings.TrimRight(w.Text, " "))
			for i, r := range letters {
				lit := max(0, min(1, (done*(float32(len(letters))+1.2)-float32(i))/1.2))
				if held {
					add(string(r), lit, halo, blur)
				} else {
					add(string(r), lit, soft(lit), 14)
				}
			}
			if space := w.Text[len(strings.TrimRight(w.Text, " ")):]; space != "" {
				add(space, done, ui.Color{}, 0)
			}
		}
	}
	return spans
}

// edges fades a line near the top or bottom of the view.
func edges(line, view ui.Rect) float32 {
	if view.H <= 0 || line.H <= 0 {
		return 1
	}
	middle := line.Y + line.H/2
	return max(0, min(1, min(middle-view.Y, view.Y+view.H-middle)/edgeFade))
}

func (a *App) lyricsView(c *ui.Context, s theme.Scheme) {
	if t, ok := a.track(a.current); ok && a.loading == 0 {
		a.findLyrics(t)
	}
	words := a.lyricsNow.lyrics
	if len(words.Lines) == 0 {
		message := "No lyrics for this song. Put a .lrc file with the same name beside it."
		if t, ok := a.track(a.current); ok && t.Video != "" {
			message = "No lyrics found for this song."
		}
		if a.lyricsNow.loading {
			message = "Looking for lyrics…"
		}
		ui.Column(c).Grow(1).Center().Gap(16).Padding(24).Children(func() {
			if a.lyricsNow.loading {
				a.loader(c, s, "loader", 52)
			}
			text(c, message, 15, 600, s.OnSurface.Alpha(0.6)).TextAlign(ui.Center)
		})
		return
	}
	look := a.lib.Settings().Look
	big := float32(28)
	if look.LyricSize > 0 {
		big = float32(look.LyricSize)
	}
	align, side := ui.Start, ui.Start
	if look.LyricCentred {
		align, side = ui.Center, ui.Center
	}
	position := a.position() + 0.15
	// The words are lit by the moment itself; only the line is picked early.
	moment := a.position() + 0.05
	now := words.At(position)
	still := a.still(c)
	bright := s.OnSurface
	glow := ui.Color{}
	if s.Dark {
		bright, glow = white, s.Primary.Alpha(0.65)
	}
	roman, more := a.lyricUnder(words)
	hidden := a.lib.Settings().Under.Hidden
	a.underBar(c, s, roman, more)
	view := ui.Scroll(c.Key("lyrics-" + itoa(a.lyricsNow.id))).TrackScroll(a.lyricScroll).Grow(1).MinHeight(0)
	seen := view.LayoutBounds()
	// Room above and below lets the first and last lines sit in the middle.
	room := max(40, seen.H/2-60)
	// The sung line is centred again once the view's height is known, and
	// after it changes.
	if room != a.fx.lyricRoom {
		a.fx.lyricRoom, a.lyricsNow.line = room, -1
		c.After(30 * time.Millisecond)
	}
	// Lines are looked at again while the music plays, a break with no words
	// included.
	if words.Synced && a.player.Playing() {
		c.After(200 * time.Millisecond)
	}
	view.Children(func() {
		column := ui.Column(c).Gap(6).Padding(room, 8, room, 8).AlignItems(ui.Stretch).MaxWidth(720).AlignSelf(ui.Center).FillWidth()
		// Under the pointer every line can be read and chosen.
		reading := column.Hovered()
		column.Children(func() {
			for i, l := range words.Lines {
				label := l.Text
				if label == "" {
					label = "♪"
				}
				away := 0
				if words.Synced {
					away = i - now
					if away < 0 {
						away = -away
					}
					if now < 0 {
						away = i + 1
					}
				}
				row := ui.ButtonBase(c.Key(i)).Column().Gap(3).AlignItems(side).Padding(9, 16, 9, 16).Radius(theme.RadiusMedium).Label(label)
				if words.Synced {
					row.Cursor(ui.CursorPointer)
					row.Background(state(row, ui.Transparent, s.OnSurface))
				}
				size, alpha := big*0.72, float32(0.88)
				if words.Synced {
					opacity, scale := lyricLook(away)
					size, alpha = big, opacity
					if reading && away != 0 {
						alpha = max(alpha, 0.6)
					}
					if still {
						scale = 1
					}
					k := row.AnimateTo("grow", scale, ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.EaseInOut})
					origin := float32(0)
					if look.LyricCentred {
						origin = 0.5
					}
					row.TransformOrigin(origin, 0.5).Scale(k, k)
					if look.LyricBlur && away > 0 && !reading && !still {
						row.Blur(min(2.8, 0.8*float32(away)+0.4))
					}
				}
				shade := row.AnimateTo("shade", alpha, ui.Animation{Duration: 360 * time.Millisecond, NonMotion: true})
				row.Opacity(shade * edges(row.LayoutBounds(), seen))
				row.Children(func() {
					sung := words.Synced && i == now
					progress := float32(1)
					if sung && !still {
						progress = float32(max(0, min(1, (position-l.At)/sungFor(words.Lines, i))))
					}
					switch {
					case sung && !still && len(l.Words) > 0 && moment < l.Words[len(l.Words)-1].End:
						long := bright
						if !s.Dark {
							long = s.Primary
						}
						ui.RichText(c, sweep(l.Words, moment, size, bright.Alpha(0.35), bright, glow, long)...).TextAlign(align).LineHeight(1.3)
						if a.player.Playing() {
							c.After(33 * time.Millisecond)
						}
					case sung && progress < 1 && len(l.Words) == 0:
						ui.RichText(c, wipe(label, size, progress, bright.Alpha(0.35), bright, glow)...).TextAlign(align).LineHeight(1.3)
						if a.player.Playing() {
							// Thirty steps a second are smooth for a wipe.
							c.After(33 * time.Millisecond)
						}
					case sung:
						shown := text(c, label, size, 800, bright).TextAlign(align).LineHeight(1.3)
						if glow.A > 0 {
							shown.TextShadow(0, 0, 14, glow)
						}
					default:
						text(c, label, size, 800, s.OnSurface).TextAlign(align).LineHeight(1.3)
					}
					if !hidden {
						underLine(c, s, i, roman, more, big, align, sung)
					}
					if sung {
						a.interludeDots(c, s, words.Lines, i, position)
					}
				})
				if i == now {
					a.followLine(row, seen, now, reading)
				}
				if row.Clicked() && words.Synced {
					a.seekTo(l.At)
				}
			}
		})
	})
}

// followLine keeps the sung line in the middle. It moves as the song does, and
// also whenever the line is found elsewhere: after the window was covered or
// put away, the view would otherwise wait for the next line to begin.
func (a *App) followLine(row ui.Element, view ui.Rect, now int, reading bool) {
	at := row.LayoutBounds()
	known := view.H > 0 && at.H > 0
	middle := at.Y + at.H/2
	astray := known && (middle < view.Y+view.H*0.25 || middle > view.Y+view.H*0.75)
	gone := known && (middle < view.Y || middle > view.Y+view.H)
	// Someone reading elsewhere with the pointer is left to it, and a glide
	// on its way is left to arrive.
	moved := now != a.lyricsNow.line
	if !moved && (!astray || reading || time.Since(a.lyricsNow.scrolled) < 900*time.Millisecond) {
		return
	}
	to := ui.ScrollIntoViewOptions{Block: ui.ScrollCenter}
	// Arriving, or from out of sight, it goes straight there.
	if a.lyricsNow.line >= 0 && !gone {
		to.Animation = &ui.Smooth
	}
	a.lyricsNow.line, a.lyricsNow.scrolled = now, time.Now()
	row.ScrollIntoView(to)
}

// interludeDots fill as a break with no words runs out.
func (a *App) interludeDots(c *ui.Context, s theme.Scheme, lines []lyrics.Line, i int, position float64) {
	if i+1 >= len(lines) {
		return
	}
	from := lines[i].At + sungFor(lines, i)
	length := lines[i+1].At - from
	if lines[i+1].At-lines[i].At < interlude || length <= 0 || position < from {
		return
	}
	progress := (position - from) / length
	ui.Row(c.Key("dots")).Gap(8).Padding(10, 0, 0, 0).Label("Instrumental").
		Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.6}}).Children(func() {
		for dot := range 3 {
			lit := float32(math.Max(0, math.Min(1, progress*3-float64(dot))))
			ui.Box(c.Key(dot)).Size(9, 9).Radius(5).Background(s.OnSurface.Alpha(0.28 + 0.72*lit))
		}
	})
}
