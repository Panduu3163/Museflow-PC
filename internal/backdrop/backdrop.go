// Package backdrop holds the colour maths behind the player's backgrounds,
// ported from the Android app's BackdropColors: everything is mixed in Oklab,
// and a cover's colours are held inside a band of lightness chosen for the
// theme, so that text stays readable on any cover.
package backdrop

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// Under white text lightness never passes DarkCeiling; under dark text it
// never drops below LightFloor.
const (
	DarkCeiling = 0.52
	LightFloor  = 0.80
)

// Lab is an Oklab colour: lightness, green to red, blue to yellow.
type Lab struct{ L, A, B float64 }

func linear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Of converts an sRGB colour.
func Of(r, g, b uint8) Lab {
	lr, lg, lb := linear(r), linear(g), linear(b)
	l := math.Cbrt(0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb)
	m := math.Cbrt(0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb)
	s := math.Cbrt(0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb)
	return Lab{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// gamma turns linear light into an sRGB byte through a table, so that no power
// is taken per pixel.
var gamma = func() (table [4097]uint8) {
	for i := range table {
		x := float64(i) / 4096
		v := 12.92 * x
		if x > 0.0031308 {
			v = 1.055*math.Pow(x, 1/2.4) - 0.055
		}
		table[i] = uint8(v*255 + 0.5)
	}
	return table
}()

func channel(v float64) uint8 { return gamma[int(max(0, min(1, v))*4096)] }

// RGB converts back to sRGB.
func (c Lab) RGB() (r, g, b uint8) {
	l := c.L + 0.3963377774*c.A + 0.2158037573*c.B
	m := c.L - 0.1055613458*c.A - 0.0638541728*c.B
	s := c.L - 0.0894841775*c.A - 1.2914855480*c.B
	l, m, s = l*l*l, m*m*m, s*s*s
	return channel(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		channel(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		channel(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)
}

// Fit holds the colour's lightness in low..high and its strength under
// maxChroma. grey drops the hue, for monochrome.
func Fit(c Lab, low, high, maxChroma float64, grey bool) Lab {
	top := high
	if low < LightFloor {
		top = min(high, DarkCeiling)
	}
	l := max(min(low, top), min(top, c.L))
	if grey {
		return Lab{L: l}
	}
	chroma := math.Hypot(c.A, c.B)
	if chroma <= 0.0001 {
		return Lab{L: l}
	}
	// A little more colour than the cover averages to, or muted covers turn
	// to mud.
	scale := min(chroma*1.2, maxChroma) / chroma
	return Lab{l, c.A * scale, c.B * scale}
}

// Mix goes from x to y.
func Mix(x, y Lab, t float64) Lab {
	return Lab{x.L + (y.L-x.L)*t, x.A + (y.A-x.A)*t, x.B + (y.B-x.B)*t}
}

const turn = 2 * math.Pi

// Mesh paints liquid colour into img: six points of the tones wander on their
// own loops, every pixel takes the colours of those near it, and two slow
// waves bend the field. patches makes each point hold its ground, so that the
// shapes can be told apart.
func Mesh(img *image.RGBA, at float64, tones []Lab, patches bool) {
	const points = 6
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if width < 2 || height < 2 || len(tones) == 0 {
		return
	}
	// A wide strip is measured as one, so the shapes stay round on it.
	strip := width > height*3
	stretchX, stretchY := 1.9, 1.0
	if strip {
		stretchX, stretchY = 5, 1
	}
	var px, py [points]float64
	var colour [points]Lab
	for i := range points {
		colour[i] = tones[[points]int{0, 1, 2, 3, 0, 1}[i]%len(tones)]
		homeX, homeY := (float64(i/2)+0.5)/3, 0.24
		if i%2 != 0 {
			homeY = 0.76
		}
		swingX, swingY := 0.22, 0.34
		if strip {
			homeX, homeY = (float64(i)+0.5)/points, 0.3
			if i%2 != 0 {
				homeY = 0.7
			}
			swingX, swingY = 0.16, 0.38
		}
		px[i] = homeX + swingX*math.Sin(turn*(at*(0.021+0.006*float64(i))+float64(i)*0.37))
		py[i] = homeY + swingY*math.Sin(turn*(at*(0.027+0.004*float64(i))+float64(i)*0.61))
	}
	bend := 1.0
	if strip {
		bend = 0.35
	}
	soft := 0.12
	if patches {
		soft = 0.035
	}
	columnU, columnV := make([]float64, width), make([]float64, width)
	for x := range width {
		u := float64(x) / float64(width-1)
		columnU[x] = u + bend*0.07*math.Sin(turn*(1.4*u-0.041*at+0.3))
		columnV[x] = bend * 0.11 * math.Sin(turn*(0.85*u+0.033*at+0.6))
	}
	for y := range height {
		v := float64(y) / float64(height-1)
		rowU := bend * 0.14 * math.Sin(turn*(0.8*v+0.037*at))
		rowV := v + bend*0.06*math.Sin(turn*(1.3*v+0.029*at))
		row := img.Pix[y*img.Stride:]
		for x := range width {
			u, w := columnU[x]+rowU, rowV+columnV[x]
			var total, l, a, b float64
			for i := range points {
				dx, dy := (u-px[i])*stretchX, (w-py[i])*stretchY
				near := dx*dx + dy*dy + soft
				pull := 1 / (near * near)
				if patches {
					pull /= near
				}
				total += pull
				l += colour[i].L * pull
				a += colour[i].A * pull
				b += colour[i].B * pull
			}
			r, g, bl := Lab{l / total, a / total, b / total}.RGB()
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = r, g, bl, 255
		}
	}
}

// Blur makes a small, soft copy of a picture for use as a background: side by
// side pixels, its colour strengthened by saturation and its light by gain.
func Blur(src image.Image, side int, saturation, gain float64) *image.RGBA {
	bounds := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	if bounds.Empty() {
		return out
	}
	// Each pixel is the average of its part of the picture.
	for y := range side {
		for x := range side {
			var r, g, b, n float64
			for sy := range 4 {
				for sx := range 4 {
					px := bounds.Min.X + (x*4+sx)*bounds.Dx()/(side*4)
					py := bounds.Min.Y + (y*4+sy)*bounds.Dy()/(side*4)
					cr, cg, cb, _ := src.At(px, py).RGBA()
					r, g, b, n = r+float64(cr>>8), g+float64(cg>>8), b+float64(cb>>8), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255})
		}
	}
	// Three passes of a box blur are close to a Gaussian one.
	radius := max(1, side/16)
	scratch := make([]uint8, len(out.Pix))
	for range 3 {
		box(scratch, out.Pix, side, radius, 4, side*4)
		box(out.Pix, scratch, side, radius, side*4, 4)
	}
	for i := 0; i < len(out.Pix); i += 4 {
		r, g, b := float64(out.Pix[i]), float64(out.Pix[i+1]), float64(out.Pix[i+2])
		grey := 0.2126*r + 0.7152*g + 0.0722*b
		for j, v := range [3]float64{r, g, b} {
			out.Pix[i+j] = uint8(max(0, min(255, (grey+(v-grey)*saturation)*gain)))
		}
	}
	return out
}

// box averages along one direction: step goes to the next pixel of a line,
// line to the next line.
func box(dst, src []uint8, side, radius, step, line int) {
	for l := range side {
		start := l * line
		for i := range side {
			for c := range 3 {
				sum := 0
				for k := -radius; k <= radius; k++ {
					sum += int(src[start+max(0, min(side-1, i+k))*step+c])
				}
				dst[start+i*step+c] = uint8(sum / (2*radius + 1))
			}
			dst[start+i*step+3] = 255
		}
	}
}

// Tones picks the colours that carry a picture and are visibly apart, the most
// present first, and fills up to four with shades of the first. A vivid colour
// counts for more than a grey of the same size.
func Tones(img *image.RGBA) [4]color.RGBA {
	type bin struct {
		n       int
		r, g, b int
	}
	bins := map[int]*bin{}
	total := 0
	bounds := img.Rect
	stride := max(1, bounds.Dx()/64)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stride {
		for x := bounds.Min.X; x < bounds.Max.X; x += stride {
			c := img.RGBAAt(x, y)
			total++
			// Only near black and near white are passed over.
			hi, lo := max(c.R, c.G, c.B), min(c.R, c.G, c.B)
			if light := (int(hi) + int(lo)) / 2; light < 13 || light > 242 {
				continue
			}
			key := int(c.R>>4)<<8 | int(c.G>>4)<<4 | int(c.B>>4)
			b := bins[key]
			if b == nil {
				b = &bin{}
				bins[key] = b
			}
			b.n, b.r, b.g, b.b = b.n+1, b.r+int(c.R), b.g+int(c.G), b.b+int(c.B)
		}
	}
	type swatch struct {
		c      color.RGBA
		lab    Lab
		n      int
		weight float64
	}
	var swatches []swatch
	for key := range bins {
		b := bins[key]
		c := color.RGBA{uint8(b.r / b.n), uint8(b.g / b.n), uint8(b.b / b.n), 255}
		lab := Of(c.R, c.G, c.B)
		swatches = append(swatches, swatch{c, lab, b.n, math.Sqrt(float64(b.n)/float64(total)) * (0.15 + 6*math.Hypot(lab.A, lab.B))})
	}
	sort.Slice(swatches, func(i, j int) bool {
		if swatches[i].weight != swatches[j].weight {
			return swatches[i].weight > swatches[j].weight
		}
		x, y := swatches[i].c, swatches[j].c
		return int(x.R)<<16|int(x.G)<<8|int(x.B) < int(y.R)<<16|int(y.G)<<8|int(y.B)
	})
	var chosen []swatch
	apart := func(x, y Lab) bool {
		dl, da, db := x.L-y.L, x.A-y.A, x.B-y.B
		return dl*dl*0.4+da*da+db*db > 0.07*0.07
	}
	for _, s := range swatches {
		if len(chosen) == 4 || s.n*50 < total {
			continue
		}
		ok := true
		for _, c := range chosen {
			ok = ok && apart(c.lab, s.lab)
		}
		if ok {
			chosen = append(chosen, s)
		}
	}
	first := color.RGBA{0x7c, 0x5c, 0xff, 255}
	switch {
	case len(chosen) > 0:
		first = chosen[0].c
	case len(swatches) > 0:
		first = swatches[0].c
	}
	var out [4]color.RGBA
	for i := range out {
		if i < len(chosen) {
			out[i] = chosen[i].c
		}
	}
	shades := []struct {
		amount float64
		to     uint8
	}{{0.35, 0}, {0.30, 255}, {0.55, 0}}
	next := max(1, len(chosen))
	out[0] = first
	for _, s := range shades {
		if next >= 4 {
			break
		}
		toward := func(v uint8) uint8 { return uint8(float64(v) + (float64(s.to)-float64(v))*s.amount) }
		out[next] = color.RGBA{toward(first.R), toward(first.G), toward(first.B), 255}
		next++
	}
	return out
}
