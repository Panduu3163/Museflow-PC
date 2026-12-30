// Package qr draws the QR code that opens the phone remote. It covers what an
// address needs: bytes, error correction level M, versions 1 to 10.
package qr

import "errors"

// Code is the square of modules; true is dark.
type Code struct {
	Size    int
	modules []bool
	fixed   []bool // finder, timing and the like, which data flows around
}

// Dark says whether the module at column x, row y is dark.
func (c *Code) Dark(x, y int) bool { return c.modules[y*c.Size+x] }

type layout struct {
	correction        int // bytes of error correction in each block
	short, shortBytes int // blocks of this many data bytes
	long              int // blocks of one more
	alignment         []int
}

var layouts = []layout{
	{10, 1, 16, 0, nil},
	{16, 1, 28, 0, []int{6, 18}},
	{26, 1, 44, 0, []int{6, 22}},
	{18, 2, 32, 0, []int{6, 26}},
	{24, 2, 43, 0, []int{6, 30}},
	{16, 4, 27, 0, []int{6, 34}},
	{18, 4, 31, 0, []int{6, 22, 38}},
	{22, 2, 38, 2, []int{6, 24, 42}},
	{22, 3, 36, 2, []int{6, 26, 46}},
	{26, 4, 43, 1, []int{6, 28, 50}},
}

// Encode makes the code for text.
func Encode(text string) (*Code, error) {
	for i, l := range layouts {
		version := i + 1
		capacity := l.short*l.shortBytes + l.long*(l.shortBytes+1)
		countBits := 8
		if version >= 10 {
			countBits = 16
		}
		if 4+countBits+8*len(text) > 8*capacity {
			continue
		}
		var bits bitstream
		bits.add(0b0100, 4) // bytes
		bits.add(len(text), countBits)
		for _, b := range []byte(text) {
			bits.add(int(b), 8)
		}
		bits.add(0, min(4, 8*capacity-bits.n))
		bits.add(0, (8-bits.n%8)%8)
		for pad := 0xec; len(bits.bytes) < capacity; pad ^= 0xec ^ 0x11 {
			bits.add(pad, 8)
		}
		return build(version, l, interleave(l, bits.bytes)), nil
	}
	return nil, errors.New("too long for a QR code")
}

type bitstream struct {
	bytes []byte
	n     int
}

func (b *bitstream) add(value, width int) {
	for i := width - 1; i >= 0; i-- {
		if b.n%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		b.bytes[b.n/8] |= byte(value>>i&1) << (7 - b.n%8)
		b.n++
	}
}

// interleave splits the data into blocks, corrects each and deals the bytes of
// all of them out in turn.
func interleave(l layout, data []byte) []byte {
	divisor := generator(l.correction)
	var blocks, checks [][]byte
	for i := range l.short + l.long {
		size := l.shortBytes
		if i >= l.short {
			size++
		}
		blocks = append(blocks, data[:size])
		checks = append(checks, remainder(data[:size], divisor))
		data = data[size:]
	}
	var out []byte
	for i := range l.shortBytes + 1 {
		for _, block := range blocks {
			if i < len(block) {
				out = append(out, block[i])
			}
		}
	}
	for i := range l.correction {
		for _, check := range checks {
			out = append(out, check[i])
		}
	}
	return out
}

// Reed–Solomon over the field of 256 that QR codes use.

func multiply(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x11d
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

func generator(degree int) []byte {
	out := make([]byte, degree)
	out[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range out {
			out[j] = multiply(out[j], root)
			if j+1 < len(out) {
				out[j] ^= out[j+1]
			}
		}
		root = multiply(root, 2)
	}
	return out
}

func remainder(data, divisor []byte) []byte {
	out := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ out[0]
		copy(out, out[1:])
		out[len(out)-1] = 0
		for i, d := range divisor {
			out[i] ^= multiply(d, factor)
		}
	}
	return out
}

func (c *Code) set(x, y int, dark bool) {
	c.modules[y*c.Size+x], c.fixed[y*c.Size+x] = dark, true
}

func build(version int, l layout, data []byte) *Code {
	size := 17 + 4*version
	c := &Code{Size: size, modules: make([]bool, size*size), fixed: make([]bool, size*size)}
	for i := range size {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	for _, centre := range [][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := centre[0]+dx, centre[1]+dy
				if x >= 0 && x < size && y >= 0 && y < size {
					ring := max(abs(dx), abs(dy))
					c.set(x, y, ring != 2 && ring != 4)
				}
			}
		}
	}
	last := len(l.alignment) - 1
	for i, x := range l.alignment {
		for j, y := range l.alignment {
			if i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0 {
				continue // the finders are there
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c.set(x+dx, y+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	if version >= 7 {
		rest := version
		for range 12 {
			rest = rest<<1 ^ rest>>11*0x1f25
		}
		bits := version<<12 | rest
		for i := range 18 {
			a, b := size-11+i%3, i/3
			c.set(a, b, bits>>i&1 != 0)
			c.set(b, a, bits>>i&1 != 0)
		}
	}
	c.format(0) // keeps the places free

	// The data winds up and down in pairs of columns from the right.
	i := 0
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for row := range size {
			for j := range 2 {
				x, y := right-j, row
				if (right+1)&2 == 0 {
					y = size - 1 - row
				}
				if !c.fixed[y*size+x] && i < 8*len(data) {
					c.modules[y*size+x] = data[i/8]>>(7-i%8)&1 != 0
					i++
				}
			}
		}
	}

	best, lowest := 0, 0
	for mask := range 8 {
		c.mask(mask)
		c.format(mask)
		if p := c.penalty(); mask == 0 || p < lowest {
			best, lowest = mask, p
		}
		c.mask(mask) // again undoes it
	}
	c.mask(best)
	c.format(best)
	return c
}

// format writes the level and mask beside the finders.
func (c *Code) format(mask int) {
	value := mask // level M is 00
	rest := value
	for range 10 {
		rest = rest<<1 ^ rest>>9*0x537
	}
	bits := (value<<10 | rest) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 != 0 }
	for i := range 6 {
		c.set(8, i, bit(i))
	}
	c.set(8, 7, bit(6))
	c.set(8, 8, bit(7))
	c.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		c.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		c.set(c.Size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, c.Size-15+i, bit(i))
	}
	c.set(8, c.Size-8, true)
}

func (c *Code) mask(kind int) {
	for y := range c.Size {
		for x := range c.Size {
			var flip bool
			switch kind {
			case 0:
				flip = (x+y)%2 == 0
			case 1:
				flip = y%2 == 0
			case 2:
				flip = x%3 == 0
			case 3:
				flip = (x+y)%3 == 0
			case 4:
				flip = (x/3+y/2)%2 == 0
			case 5:
				flip = x*y%2+x*y%3 == 0
			case 6:
				flip = (x*y%2+x*y%3)%2 == 0
			case 7:
				flip = ((x+y)%2+x*y%3)%2 == 0
			}
			if flip && !c.fixed[y*c.Size+x] {
				c.modules[y*c.Size+x] = !c.modules[y*c.Size+x]
			}
		}
	}
}

// penalty rates how hard a masked code is to read: long runs, blocks, shapes
// like a finder and an uneven share of dark.
func (c *Code) penalty() int {
	total, dark := 0, 0
	finder := []bool{true, false, true, true, true, false, true, false, false, false, false}
	for _, across := range []bool{true, false} {
		at := func(i, j int) bool {
			if across {
				return c.Dark(j, i)
			}
			return c.Dark(i, j)
		}
		for i := range c.Size {
			run := 0
			for j := range c.Size {
				if j > 0 && at(i, j) == at(i, j-1) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					total += 3
				} else if run > 5 {
					total++
				}
				if j+len(finder) <= c.Size {
					forward, backward := true, true
					for k, want := range finder {
						forward = forward && at(i, j+k) == want
						backward = backward && at(i, j+len(finder)-1-k) == want
					}
					if forward || backward {
						total += 40
					}
				}
			}
		}
	}
	for y := range c.Size {
		for x := range c.Size {
			d := c.Dark(x, y)
			if d {
				dark++
			}
			if x > 0 && y > 0 && c.Dark(x-1, y) == d && c.Dark(x, y-1) == d && c.Dark(x-1, y-1) == d {
				total += 3
			}
		}
	}
	return total + 10*(abs(dark*20-c.Size*c.Size*10)/(c.Size*c.Size))
}

func abs(n int) int { return max(n, -n) }
