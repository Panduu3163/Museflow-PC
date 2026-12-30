package player

import (
	"math"
	"strconv"
	"strings"
)

// Bands are the centre frequencies of the equalizer, in hertz.
var Bands = [10]int{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// GainLimit is the most a band can be raised or lowered, in decibels.
const GainLimit = 12

// Preset is a named equalizer curve.
type Preset struct {
	Name  string
	Gains [10]float64
}

// PresetGroup is a row of presets under one name.
type PresetGroup struct {
	Title   string
	Presets []Preset
}

// PresetGroups are the curves offered: MuseFlow's own, then Echo Music's,
// rounded to whole decibels. Its two sets named after other companies' sound
// systems go by what they do here.
var PresetGroups = []PresetGroup{
	{"Everyday", []Preset{
		{"Flat", [10]float64{}},
		{"Bass boost", [10]float64{8, 7, 5, 3, 1, 0, 0, 0, 0, 0}},
		{"Vocal", [10]float64{-2, -1, 0, 2, 4, 4, 3, 1, 0, -1}},
		{"Night", [10]float64{-4, -3, -1, 0, 1, 1, 0, -2, -3, -4}},
		{"Signature", [10]float64{3, 2, 1, 0, 0, 0, 2, 3, 4, 3}},
		{"Acoustic", [10]float64{3, 3, 1, 2, 2, 2, 3, 4, 3, 2}},
		{"Pure clarity", [10]float64{-2, -1, 0, 1, 3, 5, 6, 5, 3, 2}},
		{"Soft bass", [10]float64{4, 4, 3, 2, 1, 0, 1, 2, 2, 3}},
		{"Voice", [10]float64{-5, -3, 0, 4, 8, 8, 4, 2, 0, -2}},
	}},
	{"By genre", []Preset{
		{"Electronic", [10]float64{7, 6, 2, -1, -3, 1, 4, 6, 8, 10}},
		{"Rock", [10]float64{6, 4, 3, 1, -2, 2, 4, 5, 6, 8}},
		{"Pop", [10]float64{-3, 0, 2, 4, 5, 4, 3, 2, -1, -2}},
		{"Jazz", [10]float64{3, 2, 1, 3, 4, 4, 2, 4, 4, 4}},
	}},
	{"Spacious", []Preset{
		{"Open", [10]float64{3, 4, 4, 4, 3, 4, 5, 6, 4, 2}},
		{"Rich", [10]float64{2, 3, 4, 4, 6, 5, 5, 4, 3, 1}},
		{"Focused", [10]float64{-6, -1, 3, 4, 4, 2, 3, 2, -1, -6}},
	}},
	{"Scenes", []Preset{
		{"Music", [10]float64{4, 3, 2, 0, 1, 2, 3, 4, 6, 7}},
		{"Film", [10]float64{6, 5, 3, 0, 1, 2, 4, 5, 6, 8}},
		{"Game", [10]float64{3, 5, 4, 0, 2, 3, 6, 9, 8, 6}},
	}},
}

// Presets are all the curves, in the order of their groups.
var Presets = func() (all []Preset) {
	for _, group := range PresetGroups {
		all = append(all, group.Presets...)
	}
	return all
}()

// Levels shift how loud everything plays, in decibels, as Echo Music's and
// the Android app's loudness presets do. "" is normal.
var Levels = []struct {
	Key, Name string
	Gain      float64
}{
	{"quiet", "Quiet", -6}, {"", "Normal", 0}, {"loud", "Loud", 3}, {"aggressive", "Aggressive", 7},
}

// Tone reads Bass, Mid and Treble back from the ten bands.
func Tone(gains [10]float64) (bass, mid, treble float64) {
	return gains[1], (gains[4] + gains[5]) / 2, gains[8]
}

// Shape spreads Bass, Mid and Treble across the ten bands with the Android
// app's weights.
func Shape(bass, mid, treble float64) [10]float64 {
	out := [10]float64{
		bass * 1.1, bass, bass*0.7 + mid*0.3, bass*0.2 + mid*0.8, mid,
		mid, mid*0.8 + treble*0.2, mid*0.3 + treble*0.7, treble, treble * 1.15,
	}
	for i, g := range out {
		out[i] = math.Round(max(-GainLimit, min(GainLimit, g)))
	}
	return out
}

// Sound is how songs are to sound.
type Sound struct {
	Gains    [10]float64
	Loudness bool
	// Speed is 1 for normal; zero means 1 too.
	Speed float64
	// Level is one of Levels' keys.
	Level string
}

// Rate is the speed, kept within what stays listenable.
func (s Sound) Rate() float64 {
	if !(s.Speed > 0) || math.IsInf(s.Speed, 0) {
		return 1
	}
	return max(0.5, min(2, s.Speed))
}

// Filters is the value for ffmpeg's -af, empty when nothing changes. Only what
// has to be done while decoding is there; the equalizer and the level are
// applied by the player, where they can change while a song plays.
func (s Sound) Filters() string {
	var chain []string
	number := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	if s.Loudness {
		chain = append(chain, "loudnorm=I=-16:TP=-1.5:LRA=11")
	}
	// Last, so that the filter above sees the song at its own speed.
	if rate := s.Rate(); rate != 1 {
		chain = append(chain, "atempo="+number(rate))
	}
	return strings.Join(chain, ",")
}

// Redecodes says whether going from one sound to another needs the song
// decoded again.
func (s Sound) Redecodes(from Sound) bool { return s.Filters() != from.Filters() }
