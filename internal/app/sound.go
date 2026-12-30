package app

import (
	"log"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	audio "museflow/internal/player"
	"museflow/internal/theme"
)

func (a *App) sound() audio.Sound {
	s := a.lib.Settings()
	return audio.Sound{Gains: s.Gains, Loudness: s.Loudness, Speed: s.Speed, Level: s.Level}
}

// setSound keeps a change to the sound, which is heard at once.
func (a *App) setSound(change func(*audio.Sound)) {
	now := a.sound()
	next := now
	change(&next)
	if next == now {
		return
	}
	position := a.position()
	s := a.lib.Settings()
	s.Gains, s.Loudness, s.Speed, s.Level = next.Gains, next.Loudness, next.Speed, next.Level
	a.lib.SetSettings(s)
	a.player.SetSound(next)
	a.save()
	// The equalizer and the level are heard as they are; speed and evening
	// loudness are done while decoding, which starts again from here.
	if a.player.Loaded() && next.Redecodes(now) {
		a.seekTo(position)
	}
}

func (a *App) setCrossfade(seconds float64) {
	s := a.lib.Settings()
	s.Crossfade = seconds
	a.lib.SetSettings(s)
	a.save()
}

// sleepFor pauses playback after the given time; zero turns the timer off.
func (a *App) sleepFor(d time.Duration) {
	a.sleepAfterSong, a.sleepUntil = false, time.Time{}
	if d > 0 {
		a.sleepUntil = time.Now().Add(d)
		a.sleepMinutes = int(d / time.Minute)
	}
}

func (a *App) sleepLabel() string {
	switch {
	case a.sleepAfterSong:
		return "Stops after this song"
	case !a.sleepUntil.IsZero():
		left := int(math.Ceil(time.Until(a.sleepUntil).Minutes()))
		return "Stops in " + itoa(max(1, left)) + " min"
	}
	return "Off"
}

// checkSleep pauses when the timer runs out.
func (a *App) checkSleep() bool {
	if a.sleepUntil.IsZero() || time.Now().Before(a.sleepUntil) {
		return false
	}
	a.sleepUntil = time.Time{}
	if a.player.Playing() {
		a.player.SetPaused(true)
		a.remember()
		a.save()
	}
	a.say("Sleep timer: paused")
	return true
}

// preloadFrom is how long before its end the next song is made ready: longer
// than the longest crossfade.
const preloadFrom = 20.0

// preloadNext has the song that follows decoded before this one ends.
func (a *App) preloadNext() {
	path := ""
	t, ok := a.track(a.current)
	if ok && a.player.Playing() && !a.sleepAfterSong && t.Seconds > 0 &&
		(t.Seconds-a.player.Position().Seconds())/a.sound().Rate() <= preloadFrom {
		at := a.following(a.index + 1)
		switch {
		case a.repeat == repeatOne:
			at = a.index
		case at >= len(a.queue) && a.repeat == repeatAll:
			at = a.following(0)
		}
		if at < len(a.queue) {
			if next, ok := a.track(a.queue[at]); ok {
				if source, ready := a.source(next); ready {
					path = source
				}
			}
		}
	}
	if err := a.player.Preload(path); err != nil {
		log.Printf("preparing the next song: %v", err)
	}
}

// checkCrossfade starts the next song while the last seconds of this one play.
func (a *App) checkCrossfade() bool {
	seconds := a.lib.Settings().Crossfade
	if seconds <= 0 || a.sleepAfterSong || a.repeat == repeatOne || !a.player.Playing() {
		return false
	}
	next := a.following(a.index + 1)
	if next >= len(a.queue) {
		if a.repeat != repeatAll || len(a.queue) < 2 {
			return false
		}
		if next = a.following(0); next >= len(a.queue) {
			return false
		}
	}
	t, ok := a.track(a.current)
	// Short songs would be mostly fade.
	if !ok || t.Seconds < 3*seconds {
		return false
	}
	following, ok := a.track(a.queue[next])
	if !ok {
		return false
	}
	if _, ready := a.source(following); !ready {
		return false // its audio has not arrived; a plain change follows
	}
	position := a.player.Position().Seconds()
	left := (t.Seconds - position) / a.sound().Rate()
	if position < seconds || left > seconds || left < 0.5 {
		return false
	}
	a.start(next, 0, time.Duration(left*float64(time.Second)))
	return true
}

var (
	speeds     = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}
	crossfades = []float64{0, 3, 6, 9, 12}
	sleeps     = []int{0, 15, 30, 45, 60}
)

func (a *App) openSound() { a.soundOpen = true }

// soundDialog holds the equalizer, speed, crossfade and sleep timer.
func (a *App) soundDialog(c *ui.Context, s theme.Scheme) {
	panel := ui.Modal(c, &a.soundOpen, func() {
		_, tall := c.Size()
		ui.Scroll(c.Key("sound-scroll")).Width(660).MaxHeight(max(320, tall-80)).Children(func() {
			ui.Column(c.Key("sound")).FillWidth().Gap(16).Padding(24).Children(func() {
				now := a.sound()
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					line(c, "Sound", 22, 800, s.OnSurface).Grow(1)
					if button(c, "sound-done", "Done", nil, s.Primary, s.OnPrimary).Clicked() {
						a.soundOpen = false
					}
				})
				simple := a.lib.Settings().ToneSliders
				ui.Row(c.Key("shape")).Gap(8).AlignItems(ui.Center).Children(func() {
					line(c, "Equalizer", 14, 800, s.OnSurface).Grow(1)
					for _, mode := range []struct {
						label  string
						simple bool
					}{{"Simple", true}, {"Ten bands", false}} {
						if smallChip(c, s, "eq-"+mode.label, mode.label, simple == mode.simple) {
							settings := a.lib.Settings()
							settings.ToneSliders = mode.simple
							a.lib.SetSettings(settings)
							a.save()
						}
					}
				})
				if simple {
					a.toneSliders(c, s, now.Gains)
				} else {
					ui.Row(c.Key("bands")).Justify(ui.SpaceBetween).Children(func() {
						for i, hz := range audio.Bands {
							a.band(c, s, i, hz, now.Gains[i])
						}
					})
				}
				// The first group is enough for most; the rest wait to be asked
				// for, or show when the curve in use is one of them.
				with := func(presets []audio.Preset) bool {
					return slices.ContainsFunc(presets, func(p audio.Preset) bool { return p.Gains == now.Gains })
				}
				custom := !with(audio.Presets)
				all := a.allPresets || !custom && !with(audio.PresetGroups[0].Presets)
				shown := audio.PresetGroups[:1]
				if all {
					shown = audio.PresetGroups
				}
				for _, group := range shown {
					ui.Row(c.Key("presets-" + group.Title)).Gap(8).AlignItems(ui.Start).Children(func() {
						line(c, group.Title, 12, 700, s.OnSurfaceVariant).Width(74).Shrink(0).Padding(7, 0, 0, 0)
						ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Wrap().Children(func() {
							for _, p := range group.Presets {
								if smallChip(c, s, "preset-"+p.Name, p.Name, now.Gains == p.Gains) {
									a.setSound(func(snd *audio.Sound) { snd.Gains = p.Gains })
								}
							}
						})
					})
				}
				ui.Row(c.Key("presets-more")).Gap(8).AlignItems(ui.Center).Children(func() {
					label := "More presets"
					if all {
						label = "Fewer presets"
					}
					if smallChip(c, s, "presets-toggle", label, false) {
						a.allPresets = !all
					}
					if custom {
						line(c, "A curve of your own.", 12, 600, s.OnSurfaceVariant)
					}
				})
				option := func(title, note string, body func()) {
					ui.Row(c.Key("option-" + title)).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Width(122).Shrink(0).Children(func() {
							line(c, title, 14, 800, s.OnSurface)
							if note != "" {
								line(c, note, 12, 500, s.OnSurfaceVariant)
							}
						})
						ui.Row(c).Grow(1).Gap(6).Wrap().AlignItems(ui.Center).Children(body)
					})
				}
				option("Even loudness", "Quiet and loud alike", func() {
					on := now.Loudness
					if ui.Switch(c.Key("loudness"), &on).Label("Even loudness").Changed() {
						a.setSound(func(snd *audio.Sound) { snd.Loudness = on })
					}
				})
				option("Loudness level", "", func() {
					for _, level := range audio.Levels {
						if smallChip(c, s, "level-"+level.Name, level.Name, now.Level == level.Key) {
							a.setSound(func(snd *audio.Sound) { snd.Level = level.Key })
						}
					}
				})
				option("Speed", "", func() {
					for _, v := range speeds {
						label := strconv.FormatFloat(v, 'f', -1, 64) + "×"
						if smallChip(c, s, "speed-"+label, label, now.Rate() == v) {
							a.setSound(func(snd *audio.Sound) { snd.Speed = v })
						}
					}
				})
				option("Crossfade", "Between songs", func() {
					current := a.lib.Settings().Crossfade
					for _, v := range crossfades {
						label := "Off"
						if v > 0 {
							label = itoa(int(v)) + " s"
						}
						if smallChip(c, s, "fade-"+label, label, current == v) {
							a.setCrossfade(v)
						}
					}
				})
				option("Sleep timer", a.sleepLabel(), func() {
					for _, minutes := range sleeps {
						label, chosen := "Off", a.sleepUntil.IsZero() && !a.sleepAfterSong
						if minutes > 0 {
							label, chosen = itoa(minutes)+" min", !a.sleepUntil.IsZero() && a.sleepMinutes == minutes
						}
						if smallChip(c, s, "sleep-"+label, label, chosen) {
							a.sleepFor(time.Duration(minutes) * time.Minute)
						}
					}
					if smallChip(c, s, "sleep-song", "End of song", a.sleepAfterSong) {
						a.sleepFor(0)
						a.sleepAfterSong = true
					}
				})
			})
		})
	})
	dialog(panel, s)
}

// toneSliders are Bass, Mid and Treble, each moving several bands at once. As
// with the bands, the change is made when a slider is let go.
func (a *App) toneSliders(c *ui.Context, s theme.Scheme, gains [10]float64) {
	bass, mid, treble := audio.Tone(gains)
	held := [3]float64{bass, mid, treble}
	for i, name := range []string{"Bass", "Mid", "Treble"} {
		ui.Row(c.Key("tone-" + name)).Gap(12).AlignItems(ui.Center).Children(func() {
			line(c, name, 13, 700, s.OnSurface).Width(60)
			draft := &a.tones[i]
			if !draft.active {
				draft.value = held[i]
			}
			el := ui.SliderBase(c.Key("slider"), &draft.value, -audio.GainLimit, audio.GainLimit).Grow(1).Height(30).Label(name)
			if el.Changed() {
				draft.active = true
			}
			released := draft.active && !el.Pressed()
			track, at := s.OnSurface.Alpha(0.16), float32((draft.value+audio.GainLimit)/(2*audio.GainLimit))
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				left, width, y := r.X+7, r.W-14, r.Y+r.H/2
				knob, middle := left+width*at, left+width/2
				p.Fill(ui.Rect{X: left, Y: y - 2, W: width, H: 4}, track, 2)
				p.Fill(ui.Rect{X: min(knob, middle), Y: y - 2, W: max(knob, middle) - min(knob, middle), H: 4}, s.Primary, 2)
				p.Fill(ui.Rect{X: knob - 7, Y: y - 7, W: 14, H: 14}, s.OnSurface, 7)
			})
			shown := math.Round(draft.value)
			value := strconv.Itoa(int(shown)) + " dB"
			if shown > 0 {
				value = "+" + value
			}
			line(c, value, 12, 700, s.OnSurfaceVariant).Width(48).TextAlign(ui.End)
			if released {
				draft.active = false
				held[i] = shown
				next := audio.Shape(held[0], held[1], held[2])
				a.setSound(func(snd *audio.Sound) { snd.Gains = next })
			}
		})
	}
}

// band is one upright slider of the equalizer. The change is made when the
// slider is let go, since each one decodes the song again.
func (a *App) band(c *ui.Context, s theme.Scheme, i, hz int, gain float64) {
	name := itoa(hz)
	if hz >= 1000 {
		name = itoa(hz/1000) + "k"
	}
	ui.Column(c.Key("band-" + name)).Width(44).AlignItems(ui.Center).Gap(6).Children(func() {
		draft := &a.bands[i]
		if !draft.active {
			draft.value = gain
		}
		shown := math.Round(draft.value)
		value := strconv.Itoa(int(shown))
		if shown > 0 {
			value = "+" + value
		}
		line(c, value, 11.5, 700, s.OnSurfaceVariant)
		el := ui.SliderBase(c.Key("slider"), &draft.value, -audio.GainLimit, audio.GainLimit).
			Vertical().Size(28, 132).Label(name + " hertz")
		if el.Changed() {
			draft.active = true
		}
		released := draft.active && !el.Pressed()
		track, at := s.OnSurface.Alpha(0.16), float32((draft.value+audio.GainLimit)/(2*audio.GainLimit))
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			x, top, height := r.X+r.W/2, r.Y+7, r.H-14
			knob := top + height*(1-at)
			middle := top + height/2
			p.Fill(ui.Rect{X: x - 2, Y: top, W: 4, H: height}, track, 2)
			p.Fill(ui.Rect{X: x - 2, Y: min(knob, middle), W: 4, H: max(knob, middle) - min(knob, middle)}, s.Primary, 2)
			p.Fill(ui.Rect{X: x - 7, Y: knob - 7, W: 14, H: 14}, s.OnSurface, 7)
		})
		line(c, name, 11.5, 700, s.OnSurface)
		if released {
			draft.active = false
			gains := math.Round(draft.value)
			a.setSound(func(snd *audio.Sound) { snd.Gains[i] = gains })
		}
	})
}
