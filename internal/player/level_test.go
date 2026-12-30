package player

import (
	"encoding/binary"
	"math"
	"os/exec"
	"sync/atomic"
	"testing"
)

// The loudness levels are real filters: ffmpeg takes them and the sound is
// quieter or louder by what they say.
func TestLoudnessLevels(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	song := tone(t, ffmpeg, "1")
	level := func(s Sound) float64 {
		out, err := exec.Command(ffmpeg, DecodeArgs(song, 0, s.Filters())...).Output()
		if err != nil {
			t.Fatalf("filters %q: %v", s.Filters(), err)
		}
		// Then what the player does to it on the way to the device.
		shapedAs(s, out)
		sum := 0.0
		for i := 0; i+1 < len(out); i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(out[i:])))
			sum += v * v
		}
		return math.Sqrt(sum / float64(len(out)/2))
	}
	normal := level(Sound{})
	for _, l := range Levels {
		got := 20 * math.Log10(level(Sound{Level: l.Key})/normal)
		if math.Abs(got-l.Gain) > 0.6 {
			t.Errorf("%s changed the level by %.1f dB, not %.0f", l.Name, got, l.Gain)
		}
	}
}

func TestToneSlidersReadBack(t *testing.T) {
	bass, mid, treble := Tone(Shape(6, -4, 3))
	if bass != 6 || mid != -4 || treble != 3 {
		t.Fatalf("got %v %v %v", bass, mid, treble)
	}
	for _, g := range Shape(40, 40, -40) {
		if math.Abs(g) > GainLimit {
			t.Fatalf("a band at %v", g)
		}
	}
}

// shapedAs changes samples as the player would for this sound.
func shapedAs(s Sound, pcm []byte) {
	var want atomic.Pointer[voicing]
	want.Store(toneFor(s))
	newShaper(&want).shape(pcm)
}

// A change while a song plays is crossed over, not stepped, and reaches the new
// setting.
func TestTheEqualizerChangesWithoutAClick(t *testing.T) {
	var want atomic.Pointer[voicing]
	want.Store(toneFor(Sound{}))
	f := newShaper(&want)
	wave := func(from int) []byte {
		out := make([]byte, 4*blend*2)
		for i := range len(out) / 4 {
			v := uint16(int16(6000 * math.Sin(2*math.Pi*1000*float64(from+i)/SampleRate)))
			binary.LittleEndian.PutUint16(out[i*4:], v)
			binary.LittleEndian.PutUint16(out[i*4+2:], v)
		}
		return out
	}
	first := wave(0)
	f.shape(first)
	if string(first) != string(wave(0)) {
		t.Fatal("a flat sound was touched")
	}
	want.Store(toneFor(Sound{Level: "quiet"}))
	second := wave(len(first) / 4)
	f.shape(second)
	// The loudest jump between two samples stays that of the wave itself.
	last := float64(int16(binary.LittleEndian.Uint16(first[len(first)-4:])))
	worst := 0.0
	for i := 0; i < len(second); i += 4 {
		v := float64(int16(binary.LittleEndian.Uint16(second[i:])))
		worst, last = max(worst, math.Abs(v-last)), v
	}
	if worst > 6000*2*math.Pi*1000/SampleRate*1.05 {
		t.Fatalf("a jump of %.0f", worst)
	}
	peak := 0.0
	for i := len(second) - 400; i < len(second); i += 4 {
		peak = max(peak, math.Abs(float64(int16(binary.LittleEndian.Uint16(second[i:])))))
	}
	if math.Abs(peak-6000*math.Pow(10, -6.0/20)) > 100 {
		t.Fatalf("settled at %.0f", peak)
	}
}
