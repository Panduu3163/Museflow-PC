package player

import (
	"encoding/binary"
	"math"
	"sync/atomic"
)

// The equalizer and the loudness level are applied here, to the samples on
// their way to the device, so that a change is heard at once and the song is
// not decoded again. Echo Music Desktop does the same.

const (
	// A change is crossed over this many frames, so that it does not click.
	blend = SampleRate / 20
	// Turned up, peaks bend from the knee towards the ceiling, never past it.
	knee    = 0.89
	ceiling = 0.98
)

type biquad struct{ b0, b1, b2, a1, a2 float64 }

// voicing is one setting of the equalizer and the level.
type voicing struct {
	bands []struct {
		at int
		biquad
	}
	gain  float64
	limit bool
}

func (t *voicing) flat() bool { return t == nil || len(t.bands) == 0 && t.gain == 1 }

// toneFor works out the filters for a sound: each band as ffmpeg's equalizer
// with a width of one octave, the level lowered by the largest boost first so
// that boosted bands do not clip, and then the loudness level.
func toneFor(s Sound) *voicing {
	t := &voicing{}
	boost := 0.0
	for i, g := range s.Gains {
		if math.IsNaN(g) {
			continue
		}
		g = math.Round(max(-GainLimit, min(GainLimit, g)))
		if g == 0 {
			continue
		}
		boost = max(boost, g)
		w := 2 * math.Pi * float64(Bands[i]) / SampleRate
		a := math.Pow(10, g/40)
		alpha := math.Sin(w) * math.Sinh(math.Ln2/2*w/math.Sin(w))
		a0 := 1 + alpha/a
		t.bands = append(t.bands, struct {
			at int
			biquad
		}{i, biquad{(1 + alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha*a) / a0, -2 * math.Cos(w) / a0, (1 - alpha/a) / a0}})
	}
	level := 0.0
	for _, l := range Levels {
		if l.Key == s.Level {
			level = l.Gain
		}
	}
	t.gain = math.Pow(10, (level-boost)/20)
	t.limit = level > 0 || boost > 0
	return t
}

// memory is what each band remembers of each channel.
type memory [Channels][len(Bands)][2]float64

func (t *voicing) apply(x float64, channel int, m *memory) float64 {
	if t == nil {
		return x
	}
	for _, f := range t.bands {
		z := &m[channel][f.at]
		y := f.b0*x + z[0]
		z[0] = f.b1*x - f.a1*y + z[1]
		z[1] = f.b2*x - f.a2*y
		x = y
	}
	x *= t.gain
	if t.limit {
		if over := math.Abs(x) - knee; over > 0 {
			x = math.Copysign(knee+(ceiling-knee)*math.Tanh(over/(ceiling-knee)), x)
		}
	}
	return x
}

// shaper applies the tone asked for to one song's samples. Only the device's
// thread uses it.
type shaper struct {
	want   *atomic.Pointer[voicing]
	now    *voicing
	old    *voicing
	state  memory
	before memory
	left   int // frames of the change still to cross
}

func newShaper(want *atomic.Pointer[voicing]) *shaper { return &shaper{want: want, now: want.Load()} }

// shape changes whole frames of signed 16-bit stereo where they are.
func (f *shaper) shape(p []byte) {
	if want := f.want.Load(); want != f.now {
		f.old, f.before = f.now, f.state
		f.now, f.left = want, blend
	}
	// Untouched, the samples pass exactly as they were decoded.
	if f.left == 0 && f.now.flat() {
		f.state = memory{}
		return
	}
	for i := 0; i+Channels*2 <= len(p); i += Channels * 2 {
		for channel := range Channels {
			at := p[i+channel*2:]
			x := float64(int16(binary.LittleEndian.Uint16(at))) / 32768
			y := f.now.apply(x, channel, &f.state)
			if f.left > 0 {
				was := f.old.apply(x, channel, &f.before)
				y += (was - y) * float64(f.left) / blend
			}
			binary.LittleEndian.PutUint16(at, uint16(int16(max(-32768, min(32767, math.Round(y*32768))))))
		}
		if f.left > 0 {
			f.left--
		}
	}
}
