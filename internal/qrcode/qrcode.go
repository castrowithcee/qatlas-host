// Package qrcode encodes text as a QR code (ISO/IEC 18004) in byte mode with the error correction level L, the
// smallest version that holds it, and draws it for a terminal with half blocks.
package qrcode

import (
	"errors"
	"strings"
)

// Code is a QR code of Size modules per side.
type Code struct {
	Size    int
	modules [][]bool // [y][x], true is dark
}

// Dark says whether the module at column x and row y is dark.
func (c Code) Dark(x, y int) bool { return c.modules[y][x] }

// The error correction codewords per block and the number of blocks of the level L, by version (index 0 unused).
var (
	eccPerBlock = [41]int{0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28,
		28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30}
	numBlocks = [41]int{0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8,
		8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25}
)

// ErrTooLong is the error of data that no version holds.
var ErrTooLong = errors.New("the text is too long for a QR code")

// Encode makes the QR code of data in the smallest version that holds it, with the mask of the lowest penalty.
func Encode(data []byte) (Code, error) {
	for v := 1; v <= 40; v++ {
		if 4+countBits(v)+8*len(data) <= 8*dataCodewords(v) {
			return encode(data, v, -1), nil
		}
	}
	return Code{}, ErrTooLong
}

// encode draws data in version v with mask, or with the mask of the lowest penalty for mask -1.
func encode(data []byte, v, mask int) Code {
	m := newMatrix(v)
	m.drawCodewords(interleave(codewords(data, v), v))
	if mask < 0 {
		mask = m.bestMask()
	}
	m.applyMask(mask)
	m.drawFormat(mask)
	return Code{Size: m.size, modules: m.dark}
}

func countBits(v int) int {
	if v < 10 {
		return 8
	}
	return 16
}

// rawModules is the number of modules of version v that hold codewords, remainder bits included.
func rawModules(v int) int {
	n := (16*v+128)*v + 64
	if v >= 2 {
		align := v/7 + 2
		n -= (25*align-10)*align - 55
		if v >= 7 {
			n -= 36
		}
	}
	return n
}

func dataCodewords(v int) int { return rawModules(v)/8 - eccPerBlock[v]*numBlocks[v] }

// codewords are the data codewords: mode, length, data, terminator and padding.
func codewords(data []byte, v int) []byte {
	var b bitBuffer
	b.add(4, 4) // byte mode
	b.add(len(data), countBits(v))
	for _, x := range data {
		b.add(int(x), 8)
	}
	capacity := 8 * dataCodewords(v)
	b.add(0, min(4, capacity-len(b)))
	b.add(0, (8-len(b)%8)%8)
	out := make([]byte, 0, capacity/8)
	for i := 0; i < len(b); i += 8 {
		var x byte
		for _, bit := range b[i : i+8] {
			x <<= 1
			if bit {
				x |= 1
			}
		}
		out = append(out, x)
	}
	for pad := byte(0xEC); len(out) < capacity/8; pad ^= 0xEC ^ 0x11 {
		out = append(out, pad)
	}
	return out
}

type bitBuffer []bool

func (b *bitBuffer) add(v, n int) {
	for i := n - 1; i >= 0; i-- {
		*b = append(*b, v>>i&1 == 1)
	}
}

// interleave splits the data into blocks, adds the error correction to each and interleaves them.
func interleave(data []byte, v int) []byte {
	blocks, ecc, raw := numBlocks[v], eccPerBlock[v], rawModules(v)/8
	short, shortLen := blocks-raw%blocks, raw/blocks
	div := rsDivisor(ecc)
	var all [][]byte
	for i, k := 0, 0; i < blocks; i++ {
		n := shortLen - ecc
		if i >= short {
			n++
		}
		block := append(append([]byte{}, data[k:k+n]...), rsRemainder(data[k:k+n], div)...)
		k += n
		if i < short {
			block = append(block[:n:n], append([]byte{0}, block[n:]...)...)
		}
		all = append(all, block)
	}
	var out []byte
	for i := range shortLen + 1 {
		for j, block := range all {
			if i != shortLen-ecc || j >= short {
				out = append(out, block[i])
			}
		}
	}
	return out
}

// gfMul multiplies in GF(2^8) modulo x^8 + x^4 + x^3 + x^2 + 1.
func gfMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x1D
		z ^= (y >> i & 1) * x
	}
	return z
}

// rsDivisor is the generator polynomial of the degree, highest coefficient (always 1) left out.
func rsDivisor(degree int) []byte {
	out := make([]byte, degree)
	out[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range out {
			out[j] = gfMul(out[j], root)
			if j+1 < len(out) {
				out[j] ^= out[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return out
}

func rsRemainder(data, div []byte) []byte {
	out := make([]byte, len(div))
	for _, b := range data {
		factor := b ^ out[0]
		copy(out, out[1:])
		out[len(out)-1] = 0
		for i, d := range div {
			out[i] ^= gfMul(d, factor)
		}
	}
	return out
}

// Terminal draws the code with half blocks, two rows of modules on each line, inside a quiet zone of four modules.
// The light modules and the quiet zone are the glyphs: on a dark terminal the code shows dark on light as printed, and
// a light terminal shows it inverted inside a dark frame, which phone cameras read as well.
func (c Code) Terminal() string {
	const quiet = 4
	n := c.Size + 2*quiet
	light := func(x, y int) bool {
		x, y = x-quiet, y-quiet
		return x < 0 || y < 0 || x >= c.Size || y >= c.Size || !c.modules[y][x]
	}
	var b strings.Builder
	for y := 0; y < n; y += 2 {
		for x := range n {
			top, bottom := light(x, y), light(x, y+1)
			switch {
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
