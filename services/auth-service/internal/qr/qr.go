// Package qr draws short texts, such as the link an authenticator app scans,
// as QR codes (ISO/IEC 18004: byte mode, error correction level M).
package qr

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
)

// ErrTooLong means the text does not fit the largest supported size.
var ErrTooLong = errors.New("qr: text is too long")

// size describes one QR version at level M.
type size struct {
	ecc    int   // error correction bytes of each block
	blocks []int // data bytes of each block
	align  []int // alignment pattern centres
}

// sizes[n] is version n+1. Version 10 holds 213 bytes.
var sizes = []size{
	{10, []int{16}, nil},
	{16, []int{28}, []int{6, 18}},
	{26, []int{44}, []int{6, 22}},
	{18, []int{32, 32}, []int{6, 26}},
	{24, []int{43, 43}, []int{6, 30}},
	{16, []int{27, 27, 27, 27}, []int{6, 34}},
	{18, []int{31, 31, 31, 31}, []int{6, 22, 38}},
	{22, []int{38, 38, 39, 39}, []int{6, 24, 42}},
	{22, []int{36, 36, 36, 37, 37}, []int{6, 26, 46}},
	{26, []int{43, 43, 43, 43, 44}, []int{6, 28, 50}},
}

// Code is a square of modules, true for dark, without the quiet zone.
type Code [][]bool

// Encode draws text.
func Encode(text string) (Code, error) {
	for i, sz := range sizes {
		if data, ok := dataBytes(text, i+1, sz); ok {
			return draw(i+1, sz, interleave(data, sz)), nil
		}
	}
	return nil, ErrTooLong
}

// PNG draws c as a black and white picture with its quiet zone, scale pixels to
// a module.
func (c Code) PNG(scale int) ([]byte, error) {
	const quiet = 4
	side := (len(c) + 2*quiet) * scale
	img := image.NewPaletted(image.Rect(0, 0, side, side), color.Palette{color.White, color.Black})
	for y := range side {
		for x := range side {
			row, col := y/scale-quiet, x/scale-quiet
			if row >= 0 && col >= 0 && row < len(c) && col < len(c) && c[row][col] {
				img.SetColorIndex(x, y, 1)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("qr: encode png: %w", err)
	}
	return b.Bytes(), nil
}

// Terminal draws c two rows to a line, with its quiet zone. Light modules are
// the printed ones, for a dark terminal.
func (c Code) Terminal() string {
	const quiet = 2
	light := func(x, y int) bool {
		return x < 0 || y < 0 || x >= len(c) || y >= len(c) || !c[y][x]
	}
	var b strings.Builder
	for y := -quiet; y < len(c)+quiet; y += 2 {
		for x := -quiet; x < len(c)+quiet; x++ {
			switch top, bottom := light(x, y), light(x, y+1); {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// dataBytes is text with its header and padding, or false when it does not fit.
func dataBytes(text string, version int, sz size) ([]byte, bool) {
	capacity := 0
	for _, n := range sz.blocks {
		capacity += n
	}
	countBits := 8
	if version >= 10 {
		countBits = 16
	}
	if 4+countBits+8*len(text) > 8*capacity {
		return nil, false
	}
	var bits []bool
	add := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	add(0b0100, 4) // byte mode
	add(len(text), countBits)
	for i := range len(text) {
		add(int(text[i]), 8)
	}
	add(0, min(4, 8*capacity-len(bits)))
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	for pad := 0xEC; len(bits) < 8*capacity; pad ^= 0xEC ^ 0x11 {
		add(pad, 8)
	}
	data := make([]byte, capacity)
	for i, bit := range bits {
		if bit {
			data[i/8] |= 1 << (7 - i%8)
		}
	}
	return data, true
}

// interleave splits data into blocks and mixes them with their correction
// bytes in the order they are drawn.
func interleave(data []byte, sz size) []byte {
	var blocks, checks [][]byte
	longest := 0
	for _, n := range sz.blocks {
		blocks = append(blocks, data[:n])
		checks = append(checks, correction(data[:n], sz.ecc))
		data = data[n:]
		longest = max(longest, n)
	}
	var out []byte
	for i := range longest {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := range sz.ecc {
		for _, c := range checks {
			out = append(out, c[i])
		}
	}
	return out
}

// multiply works in GF(256) with the QR polynomial 0x11D.
func multiply(a, b byte) byte {
	var product byte
	for ; b > 0; b >>= 1 {
		if b&1 == 1 {
			product ^= a
		}
		carry := a&0x80 != 0
		a <<= 1
		if carry {
			a ^= 0x1D
		}
	}
	return product
}

// correction returns the n Reed-Solomon bytes of data.
func correction(data []byte, n int) []byte {
	generator := make([]byte, n) // without its leading 1
	generator[n-1] = 1
	root := byte(1)
	for range n {
		for j := range n {
			generator[j] = multiply(generator[j], root)
			if j+1 < n {
				generator[j] ^= generator[j+1]
			}
		}
		root = multiply(root, 2)
	}
	rest := make([]byte, n)
	for _, b := range data {
		factor := b ^ rest[0]
		copy(rest, rest[1:])
		rest[n-1] = 0
		for i := range rest {
			rest[i] ^= multiply(generator[i], factor)
		}
	}
	return rest
}

type canvas struct {
	dark, fixed [][]bool
}

func (c *canvas) set(x, y int, dark bool) {
	c.dark[y][x], c.fixed[y][x] = dark, true
}

func draw(version int, sz size, stream []byte) Code {
	n := 17 + 4*version
	c := &canvas{}
	for range n {
		c.dark = append(c.dark, make([]bool, n))
		c.fixed = append(c.fixed, make([]bool, n))
	}
	c.patterns(version, sz)
	c.data(stream)

	best, bestPenalty := 0, -1
	for mask := range 8 {
		c.mask(mask)
		c.format(mask)
		if p := c.penalty(); bestPenalty < 0 || p < bestPenalty {
			best, bestPenalty = mask, p
		}
		c.mask(mask) // the same mask again takes it off
	}
	c.mask(best)
	c.format(best)
	return c.dark
}

// patterns draws everything that does not depend on the data.
func (c *canvas) patterns(version int, sz size) {
	n := len(c.dark)
	for i := range n {
		c.set(6, i, i%2 == 0)
		c.set(i, 6, i%2 == 0)
	}
	for _, corner := range [][2]int{{3, 3}, {n - 4, 3}, {3, n - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := corner[0]+dx, corner[1]+dy
				if x >= 0 && y >= 0 && x < n && y < n {
					ring := max(dx, -dx, dy, -dy)
					c.set(x, y, ring != 2 && ring != 4)
				}
			}
		}
	}
	for _, y := range sz.align {
		for _, x := range sz.align {
			last := sz.align[len(sz.align)-1]
			if x == 6 && y == 6 || x == 6 && y == last || x == last && y == 6 {
				continue // a corner pattern is there
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c.set(x+dx, y+dy, max(dx, -dx, dy, -dy) != 1)
				}
			}
		}
	}
	c.format(0) // reserves its place
	if version >= 7 {
		bits := withRemainder(version, 12, 0x1F25)
		for i := range 18 {
			a, b := n-11+i%3, i/3
			c.set(a, b, bits>>i&1 == 1)
			c.set(b, a, bits>>i&1 == 1)
		}
	}
}

// withRemainder appends the BCH check bits of value.
func withRemainder(value, bits, polynomial int) int {
	rest := value
	for range bits {
		rest = rest<<1 ^ (rest>>(bits-1))*polynomial
	}
	return value<<bits | rest
}

// format draws the two copies of the level and mask.
func (c *canvas) format(mask int) {
	n := len(c.dark)
	bits := withRemainder(mask, 10, 0x537) ^ 0x5412 // level M is 00
	bit := func(i int) bool { return bits>>i&1 == 1 }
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
		c.set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(8, n-15+i, bit(i))
	}
	c.set(8, n-8, true)
}

// data fills the free modules in the zigzag order of the standard.
func (c *canvas) data(stream []byte) {
	n, i := len(c.dark), 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := range n {
			y := step
			if (right+1)&2 == 0 {
				y = n - 1 - step
			}
			for _, x := range []int{right, right - 1} {
				if !c.fixed[y][x] && i < 8*len(stream) {
					c.dark[y][x] = stream[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (c *canvas) mask(mask int) {
	for y := range c.dark {
		for x := range c.dark {
			var flip bool
			switch mask {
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
			if flip && !c.fixed[y][x] {
				c.dark[y][x] = !c.dark[y][x]
			}
		}
	}
}

// penalty is lower for a picture that is easier to read: few long runs, few
// solid squares, and nothing that looks like a corner pattern.
func (c *canvas) penalty() int {
	n, total, dark := len(c.dark), 0, 0
	line := func(at func(int) bool) {
		run, window := 0, 0
		for i := range n {
			if i > 0 && at(i) == at(i-1) {
				run++
			} else {
				run = 1
			}
			if run == 5 {
				total += 3
			} else if run > 5 {
				total++
			}
			window = window << 1 & 0x7FF
			if at(i) {
				window |= 1
			}
			if i >= 10 && (window == 0b10111010000 || window == 0b00001011101) {
				total += 40
			}
		}
	}
	for i := range n {
		line(func(j int) bool { return c.dark[i][j] })
		line(func(j int) bool { return c.dark[j][i] })
		for j := range n {
			if c.dark[i][j] {
				dark++
			}
			if i > 0 && j > 0 && c.dark[i][j] == c.dark[i-1][j] && c.dark[i][j] == c.dark[i][j-1] && c.dark[i][j] == c.dark[i-1][j-1] {
				total += 3
			}
		}
	}
	off := dark*20 - n*n*10
	return total + max(off, -off)/(n*n)*10
}
