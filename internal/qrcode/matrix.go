package qrcode

// matrix is a code under construction: the modules and which of them belong to a function pattern.
type matrix struct {
	size     int
	dark, fn [][]bool
}

// newMatrix draws the function patterns of version v: timing, finders, alignment, reserved format and version.
func newMatrix(v int) *matrix {
	size := 4*v + 17
	m := &matrix{size: size, dark: make([][]bool, size), fn: make([][]bool, size)}
	for y := range size {
		m.dark[y], m.fn[y] = make([]bool, size), make([]bool, size)
	}
	for i := range size {
		m.set(6, i, i%2 == 0)
		m.set(i, 6, i%2 == 0)
	}
	m.finder(3, 3)
	m.finder(size-4, 3)
	m.finder(3, size-4)
	pos := alignmentPositions(v)
	last := len(pos) - 1
	for i, y := range pos {
		for j, x := range pos {
			if !(i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0) {
				m.alignment(x, y)
			}
		}
	}
	m.drawFormat(0)
	m.drawVersion(v)
	return m
}

func (m *matrix) set(x, y int, dark bool) {
	m.dark[y][x], m.fn[y][x] = dark, true
}

func chebyshev(dx, dy int) int { return max(dx, -dx, dy, -dy) }

// finder draws a finder pattern with its separator around the centre x, y.
func (m *matrix) finder(x, y int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			if xx, yy := x+dx, y+dy; xx >= 0 && xx < m.size && yy >= 0 && yy < m.size {
				d := chebyshev(dx, dy)
				m.set(xx, yy, d != 2 && d != 4)
			}
		}
	}
}

func (m *matrix) alignment(x, y int) {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			m.set(x+dx, y+dy, chebyshev(dx, dy) != 1)
		}
	}
}

// alignmentPositions are the centres of the alignment patterns on each axis, ascending.
func alignmentPositions(v int) []int {
	if v == 1 {
		return nil
	}
	n := v/7 + 2
	step := (v*8 + n*3 + 5) / (n*4 - 4) * 2
	out := make([]int, n)
	out[0] = 6
	for i, p := n-1, 4*v+10; i >= 1; i, p = i-1, p-step {
		out[i] = p
	}
	return out
}

// drawFormat draws both copies of the format information of the level L with mask, and the dark module.
func (m *matrix) drawFormat(mask int) {
	data := 1<<3 | mask // level L is 01
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		m.set(8, i, bit(i))
	}
	m.set(8, 7, bit(6))
	m.set(8, 8, bit(7))
	m.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		m.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		m.set(m.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		m.set(8, m.size-15+i, bit(i))
	}
	m.set(8, m.size-8, true)
}

// drawVersion draws both copies of the version information, from version 7 on.
func (m *matrix) drawVersion(v int) {
	if v < 7 {
		return
	}
	rem := v
	for range 12 {
		rem = rem<<1 ^ (rem>>11)*0x1F25
	}
	bits := v<<12 | rem
	for i := range 18 {
		dark := bits>>i&1 == 1
		a, b := m.size-11+i%3, i/3
		m.set(a, b, dark)
		m.set(b, a, dark)
	}
}

// drawCodewords places the bits in the zigzag of two columns, from the bottom right, around the function patterns.
func (m *matrix) drawCodewords(data []byte) {
	i := 0
	for right := m.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		upward := (right+1)&2 == 0
		for vert := range m.size {
			y := vert
			if upward {
				y = m.size - 1 - vert
			}
			for j := range 2 {
				if x := right - j; !m.fn[y][x] && i < len(data)*8 {
					m.dark[y][x] = data[i>>3]>>(7-i&7)&1 == 1
					i++
				}
			}
		}
	}
}

func maskBit(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	}
	return ((x+y)%2+x*y%3)%2 == 0
}

// applyMask inverts the modules outside the function patterns where the mask says so; twice undoes it.
func (m *matrix) applyMask(mask int) {
	for y := range m.size {
		for x := range m.size {
			if !m.fn[y][x] && maskBit(mask, x, y) {
				m.dark[y][x] = !m.dark[y][x]
			}
		}
	}
}

func (m *matrix) bestMask() int {
	best, lowest := 0, -1
	for mask := range 8 {
		m.applyMask(mask)
		m.drawFormat(mask)
		if p := m.penalty(); lowest < 0 || p < lowest {
			best, lowest = mask, p
		}
		m.applyMask(mask)
	}
	return best
}
