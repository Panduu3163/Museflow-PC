package player

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func tone(t *testing.T, ffmpeg string, seconds string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tone.wav")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration="+seconds, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

func TestDecodeGivesTheExpectedSamplesAndSeeks(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	song := tone(t, ffmpeg, "3")
	for at, want := range map[time.Duration]int{0: 3 * bytesPerSec, 2 * time.Second: bytesPerSec} {
		out, err := exec.Command(ffmpeg, DecodeArgs(song, at, "")...).Output()
		if err != nil {
			t.Fatal(err)
		}
		if diff := len(out) - want; diff < -bytesPerSec/20 || diff > bytesPerSec/20 {
			t.Errorf("from %v: %d bytes, want about %d", at, len(out), want)
		}
	}
}

// Plays silently through the real sound device: position must advance and the
// end must be reported. Set MUSEFLOW_AUDIO_TEST=1 to run it.
func TestSilentPlaybackOnTheDevice(t *testing.T) {
	if os.Getenv("MUSEFLOW_AUDIO_TEST") == "" {
		t.Skip("set MUSEFLOW_AUDIO_TEST=1 to use the sound device")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	p := New(ffmpeg)
	p.SetVolume(0)
	if err := p.Play(tone(t, ffmpeg, "2"), 0, false); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	time.Sleep(900 * time.Millisecond)
	if got := p.Position(); got < 400*time.Millisecond || got > 1500*time.Millisecond {
		t.Errorf("position after 0.9s: %v", got)
	}
	p.SetPaused(true)
	paused := p.Position()
	time.Sleep(300 * time.Millisecond)
	if diff := p.Position() - paused; diff > 100*time.Millisecond {
		t.Errorf("position moved %v while paused", diff)
	}
	p.SetPaused(false)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if done, err := p.Ended(); done {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never ended; position %v", p.Position())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := p.Play(filepath.Join(t.TempDir(), "missing.wav"), 0, false); err == nil {
		t.Error("a missing file must be an error")
	}
}

// Speed moves the position faster, and a fade hands over to the next song.
func TestSilentSpeedAndFadeOnTheDevice(t *testing.T) {
	if os.Getenv("MUSEFLOW_AUDIO_TEST") == "" {
		t.Skip("set MUSEFLOW_AUDIO_TEST=1 to use the sound device")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	p := New(ffmpeg)
	p.SetVolume(0)
	p.SetSound(Sound{Speed: 2})
	first, second := tone(t, ffmpeg, "20"), tone(t, ffmpeg, "20")
	if err := p.Play(first, 0, false); err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	time.Sleep(time.Second)
	if got := p.Position(); got < 1400*time.Millisecond || got > 2600*time.Millisecond {
		t.Errorf("position after a second at double speed: %v", got)
	}
	if err := p.Fade(second, 500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	fading := p.leaving != nil
	p.mu.Unlock()
	if !fading || p.Position() > 500*time.Millisecond {
		t.Errorf("fading %v, position %v", fading, p.Position())
	}
	time.Sleep(900 * time.Millisecond)
	p.mu.Lock()
	left, gain := p.leaving, p.session.gain
	p.mu.Unlock()
	if left != nil || gain < 0.99 || !p.Playing() {
		t.Errorf("after the fade: old song %v, gain %v", left != nil, gain)
	}
}
