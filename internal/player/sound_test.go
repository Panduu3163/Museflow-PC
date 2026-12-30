package player

import (
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFiltersAreEmptyWhenNothingChangesAndGuardAgainstClipping(t *testing.T) {
	if f := (Sound{}).Filters(); f != "" {
		t.Fatalf("flat sound has filters %q", f)
	}
	bass := Sound{Gains: Presets[1].Gains, Loudness: true, Speed: 1.5}
	if f := bass.Filters(); f != "loudnorm=I=-16:TP=-1.5:LRA=11,atempo=1.5" {
		t.Fatalf("got %q", f)
	}
	// The equalizer is the player's own, and starts nothing again.
	if (Sound{Gains: Presets[1].Gains, Level: "loud"}).Redecodes(Sound{}) || !bass.Redecodes(Sound{}) {
		t.Fatal("the wrong changes decode again")
	}
	wild := Sound{Gains: [10]float64{99, math.NaN()}, Speed: 9}
	if wild.Rate() != 2 || wild.Filters() != "atempo=2" {
		t.Fatalf("got %q at %v", wild.Filters(), wild.Rate())
	}
	if shaped := toneFor(wild); len(shaped.bands) != 1 || math.Abs(20*math.Log10(shaped.gain)+12) > 0.01 {
		t.Fatalf("got %+v", shaped)
	}
}

// ffmpeg takes a filter it does not understand as an error, but only the
// output shows that the sound changed as asked.
func TestFfmpegAppliesTheEqualizerAndSpeed(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not on the PATH")
	}
	tone := filepath.Join(t.TempDir(), "tone.wav")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=3",
		"-ac", "2", tone).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	render := func(s Sound) (samples int, level float64) {
		out, err := exec.Command(ffmpeg, DecodeArgs(tone, 0, s.Filters())...).Output()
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
		return len(out) / 2, math.Sqrt(sum / float64(len(out)/2))
	}
	length, flat := render(Sound{})
	for _, preset := range Presets[1:] {
		_, level := render(Sound{Gains: preset.Gains})
		boost := 0.0
		for _, g := range preset.Gains {
			boost = max(boost, g)
		}
		// At 1 kHz the result is that band's gain less the clipping guard.
		// Neighbouring one-octave bands overlap, so a few decibels are allowed.
		off := 20 * math.Log10(level/flat/math.Pow(10, (preset.Gains[5]-boost)/20))
		if math.Abs(off) > 2.5 {
			t.Errorf("%s is %.1f dB from the expected level", preset.Name, off)
		}
	}
	// The test tone is quiet, well under the loudness target.
	if _, level := render(Sound{Loudness: true}); level < flat*1.5 {
		t.Errorf("loudness evening changed %.0f to %.0f", flat, level)
	}
	fast, _ := render(Sound{Speed: 2})
	if ratio := float64(fast) / float64(length); math.Abs(ratio-0.5) > 0.05 {
		t.Errorf("double speed gave a length ratio of %.2f", ratio)
	}
}
