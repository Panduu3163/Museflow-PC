package qr

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSizesAndLimits(t *testing.T) {
	for _, c := range []struct{ length, size int }{{1, 21}, {14, 21}, {15, 25}, {62, 33}, {180, 53}, {213, 57}} {
		code, err := Encode(strings.Repeat("a", c.length))
		if err != nil || code.Size != c.size {
			t.Fatalf("%d bytes: %v, %v", c.length, code, err)
		}
	}
	if _, err := Encode(strings.Repeat("a", 214)); err == nil {
		t.Fatal("want an error")
	}
}

// ffmpeg's QR reader, when it has one, reads back every version.
func TestAReaderCanReadThem(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	if out, _ := exec.Command(ffmpeg, "-hide_banner", "-filters").Output(); !strings.Contains(string(out), " quirc ") {
		t.Skip("this ffmpeg cannot read QR codes")
	}
	for i, length := range []int{10, 25, 40, 60, 80, 100, 120, 150, 175, 205} {
		text := fmt.Sprintf("http://192.168.1.20:45872/#key=%s", strings.Repeat("Ab3_-xyz", 30))[:length]
		code, err := Encode(text)
		if err != nil {
			t.Fatal(err)
		}
		const scale, quiet = 6, 4
		side := (code.Size + 2*quiet) * scale
		img := image.NewGray(image.Rect(0, 0, side, side))
		for y := range side {
			for x := range side {
				mx, my := x/scale-quiet, y/scale-quiet
				dark := mx >= 0 && my >= 0 && mx < code.Size && my < code.Size && code.Dark(mx, my)
				if !dark {
					img.SetGray(x, y, color.Gray{255})
				}
			}
		}
		file := filepath.Join(t.TempDir(), "code.png")
		f, err := os.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
		out, err := exec.Command(ffmpeg, "-hide_banner", "-v", "verbose", "-i", file, "-vf", "quirc", "-f", "null", "-").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "payload: "+text+"\n") && !strings.Contains(string(out), "payload: "+text+"\r") {
			t.Errorf("version %d, %d bytes: not read back\n%s", i+1, length, out)
		}
	}
}
