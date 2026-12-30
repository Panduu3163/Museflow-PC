// Package theme grows every colour of the app from one seed colour, as the
// Android app does with Material 3: tonal palettes in OKLCH, then named roles.
package theme

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Seed is MuseFlow's "Aurora Violet", the Android app's default.
var Seed = ui.Hex("#7c5cff")

// Scheme is the set of colour roles the views use.
type Scheme struct {
	Dark bool

	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer ui.Color
	SecondaryContainer, OnSecondaryContainer, Tertiary       ui.Color

	Background, Surface, SurfaceLow, SurfaceHigh, SurfaceHighest ui.Color
	OnSurface, OnSurfaceVariant, Outline, OutlineVariant         ui.Color
}

// Radius steps shared with the Android app.
const (
	RadiusSmall  float32 = 8
	RadiusMedium float32 = 12
	RadiusLarge  float32 = 16
	RadiusXL     float32 = 24
	RadiusXXL    float32 = 28
	RadiusFull   float32 = 999
)

// New derives a light or dark scheme from seed.
func New(seed ui.Color, dark bool) Scheme { return Styled(seed, dark, "") }

// Styled is New with the colour used more or less boldly, as the palettes of
// Echo Music do: "vibrant", "expressive", whose accents drift away from the
// seed, and "neutral", with only a trace of it. Anything else is the calm one.
func Styled(seed ui.Color, dark bool, palette string) Scheme {
	_, chroma, hue := oklch(seed)
	primary := math.Min(chroma, 0.15)
	// How far the second and third colours stand from the first, how much of
	// it they keep, and how much tints the surfaces.
	second, third, share, surface := 0.0, 62.0, 0.45, 1.0
	switch palette {
	case "vibrant":
		primary = math.Max(math.Min(chroma*1.35, 0.2), 0.16)
		share, surface = 0.75, 2.2
	case "expressive":
		second, third, share, surface = 48, 130, 0.7, 1.5
	case "neutral":
		primary = math.Min(chroma, 0.045)
		share, surface = 0.3, 0.35
	}
	if chroma < 0.02 {
		primary = 0
	}
	pick := func(light, darkTone float64) float64 {
		if dark {
			return darkTone
		}
		return light
	}
	p := func(t float64) ui.Color { return tone(hue, primary, t) }
	s := func(t float64) ui.Color { return tone(math.Mod(hue+second, 360), primary*share, t) }
	n := func(t float64) ui.Color { return tone(hue, math.Min(primary, 0.022*surface), t) }
	nv := func(t float64) ui.Color { return tone(hue, math.Min(primary, 0.036*surface), t) }

	return Scheme{
		Dark:                 dark,
		Primary:              p(pick(42, 82)),
		OnPrimary:            p(pick(100, 22)),
		PrimaryContainer:     p(pick(90, 33)),
		OnPrimaryContainer:   p(pick(14, 92)),
		SecondaryContainer:   s(pick(89, 30)),
		OnSecondaryContainer: s(pick(14, 92)),
		Tertiary:             tone(math.Mod(hue+third, 360), primary*0.7, pick(42, 80)),
		Background:           n(pick(95, 5)),
		Surface:              n(pick(98.5, 8)),
		SurfaceLow:           n(pick(96, 11)),
		SurfaceHigh:          n(pick(92.5, 17)),
		SurfaceHighest:       n(pick(89, 22)),
		OnSurface:            n(pick(11, 92)),
		OnSurfaceVariant:     nv(pick(32, 76)),
		Outline:              nv(pick(52, 58)),
		OutlineVariant:       nv(pick(82, 28)),
	}
}

// PureBlack turns a dark scheme's surfaces to the Android app's black ladder,
// so that OLED screens switch pixels off.
func PureBlack(s Scheme) Scheme {
	s.Background, s.Surface = ui.Hex("#000000"), ui.Hex("#000000")
	s.SurfaceLow, s.SurfaceHigh, s.SurfaceHighest = ui.Hex("#0c0c0c"), ui.Hex("#1b1b1b"), ui.Hex("#222222")
	return s
}

// tone is the colour of a hue and chroma at a CIE lightness of 0 to 100.
func tone(hue, chroma, t float64) ui.Color {
	t = math.Max(0, math.Min(100, t))
	var y float64
	if t > 8 {
		y = math.Pow((t+16)/116, 3)
	} else {
		y = t / 903.2963
	}
	return fromOklch(math.Cbrt(y), chroma, hue)
}

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func toSRGB(v float64) uint8 {
	v = math.Max(0, math.Min(1, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
}

func oklch(c ui.Color) (l, chroma, hue float64) {
	r, g, b := toLinear(c.R), toLinear(c.G), toLinear(c.B)
	x := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	y := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	z := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*x + 0.7936177850*y - 0.0040720468*z
	a := 1.9779984951*x - 2.4285922050*y + 0.4505937099*z
	bb := 0.0259040371*x + 0.7827717662*y - 0.8086757660*z
	hue = math.Mod(math.Atan2(bb, a)*180/math.Pi+360, 360)
	return l, math.Hypot(a, bb), hue
}

func linearFromOklab(l, a, b float64) (float64, float64, float64) {
	x := l + 0.3963377774*a + 0.2158037573*b
	y := l - 0.1055613458*a - 0.0638541728*b
	z := l - 0.0894841775*a - 1.2914855480*b
	x, y, z = x*x*x, y*y*y, z*z*z
	return 4.0767416621*x - 3.3077115913*y + 0.2309699292*z,
		-1.2684380046*x + 2.6097574011*y - 0.3413193965*z,
		-0.0041960863*x - 0.7034186147*y + 1.7076147010*z
}

// fromOklch converts to sRGB, giving up chroma until the colour fits.
func fromOklch(l, chroma, hue float64) ui.Color {
	sin, cos := math.Sincos(hue * math.Pi / 180)
	fits := func(c float64) bool {
		r, g, b := linearFromOklab(l, c*cos, c*sin)
		const e = 1e-4
		return r >= -e && r <= 1+e && g >= -e && g <= 1+e && b >= -e && b <= 1+e
	}
	if !fits(chroma) {
		low, high := 0.0, chroma
		for range 24 {
			if mid := (low + high) / 2; fits(mid) {
				low = mid
			} else {
				high = mid
			}
		}
		chroma = low
	}
	r, g, b := linearFromOklab(l, chroma*cos, chroma*sin)
	return ui.RGB(toSRGB(r), toSRGB(g), toSRGB(b))
}

// Contrast is the WCAG contrast ratio of two opaque colours.
func Contrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		return 0.2126*toLinear(c.R) + 0.7152*toLinear(c.G) + 0.0722*toLinear(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}
