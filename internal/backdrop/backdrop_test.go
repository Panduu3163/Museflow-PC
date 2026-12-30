package backdrop

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestColoursSurviveTheRoundTrip(t *testing.T) {
	for _, c := range [][3]uint8{{0, 0, 0}, {255, 255, 255}, {124, 92, 255}, {232, 74, 42}, {20, 200, 90}} {
		r, g, b := Of(c[0], c[1], c[2]).RGB()
		for i, got := range []uint8{r, g, b} {
			if math.Abs(float64(got)-float64(c[i])) > 1 {
				t.Fatalf("%v came back as %d %d %d", c, r, g, b)
			}
		}
	}
}

// White text must stay readable whatever the cover.
func TestAWhiteCoverIsHeldDarkUnderWhiteText(t *testing.T) {
	white := Of(255, 255, 255)
	if got := Fit(white, 0.30, 0.90, 0.14, false); got.L > DarkCeiling {
		t.Fatalf("lightness %v", got.L)
	}
	if got := Fit(Of(0, 0, 0), 0.81, 0.85, 0.1, false); got.L < LightFloor {
		t.Fatalf("lightness %v", got.L)
	}
	if got := Fit(Of(232, 74, 42), 0.3, 0.4, 0.14, true); got.A != 0 || got.B != 0 {
		t.Fatalf("monochrome kept a hue: %+v", got)
	}
}

func TestTheMeshStaysWithinItsTones(t *testing.T) {
	tones := []Lab{Of(124, 92, 255), Of(10, 10, 40), Of(232, 74, 42), Of(5, 5, 5)}
	for i := range tones {
		tones[i] = Fit(tones[i], 0.15, 0.5, 0.14, false)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for _, patches := range []bool{false, true} {
		Mesh(img, 12.5, tones, patches)
		for i := 0; i < len(img.Pix); i += 4 {
			if l := Of(img.Pix[i], img.Pix[i+1], img.Pix[i+2]).L; l > 0.53 || img.Pix[i+3] != 255 {
				t.Fatalf("pixel %d has lightness %v", i/4, l)
			}
		}
	}
	strip := image.NewRGBA(image.Rect(0, 0, 112, 20))
	Mesh(strip, 3, tones, true)
}

func TestBlurAndTones(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			c := color.RGBA{230, 30, 30, 255}
			switch {
			case x >= 60:
				c = color.RGBA{20, 60, 220, 255}
			case y >= 80:
				c = color.RGBA{2, 2, 2, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	tones := Tones(img)
	if tones[0].R < 200 || tones[1].B < 200 {
		t.Fatalf("got %v", tones)
	}
	if tones[2] == (color.RGBA{}) || tones[3] == (color.RGBA{}) {
		t.Fatal("not filled up to four")
	}
	small := Blur(img, 48, 1.2, 1)
	left, right := small.RGBAAt(2, 2), small.RGBAAt(45, 2)
	if left.R < left.B || right.B < right.R {
		t.Fatalf("left %v right %v", left, right)
	}
	// An empty or black picture still gives colours.
	if Tones(image.NewRGBA(image.Rect(0, 0, 10, 10)))[0].A != 255 {
		t.Fatal("no colour")
	}
}
