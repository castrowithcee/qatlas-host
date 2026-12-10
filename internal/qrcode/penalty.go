package qrcode

// penalty scores the masked code with the four rules of the standard; the mask with the lowest score is used.
func (m *matrix) penalty() int {
	p := 0
	for i := range m.size {
		row, col := make([]bool, m.size), make([]bool, m.size)
		for j := range m.size {
			row[j], col[j] = m.dark[i][j], m.dark[j][i]
		}
		p += linePenalty(row) + linePenalty(col)
	}
	dark := 0
	for y := range m.size {
		for x := range m.size {
			if m.dark[y][x] {
				dark++
			}
			if x+1 < m.size && y+1 < m.size && m.dark[y][x] == m.dark[y][x+1] && m.dark[y][x] == m.dark[y+1][x] && m.dark[y][x] == m.dark[y+1][x+1] {
				p += 3
			}
		}
	}
	total := m.size * m.size
	return p + 10*((max(dark*20-total*10, total*10-dark*20)+total-1)/total-1)
}

// linePenalty scores runs of five or more modules of one colour and patterns like a finder (1:1:3:1:1) with four
// light modules on one side; outside the code counts as light.
func linePenalty(line []bool) int {
	p, run := 0, 1
	for i := 1; i <= len(line); i++ {
		if i < len(line) && line[i] == line[i-1] {
			run++
			continue
		}
		if run >= 5 {
			p += run - 2
		}
		run = 1
	}
	at := func(i int) bool { return i >= 0 && i < len(line) && line[i] }
	finder := []bool{true, false, true, true, true, false, true}
	for i := -4; i+7 <= len(line)+4; i++ {
		match := true
		for k, d := range finder {
			match = match && at(i+k) == d
		}
		if match && (lightRun(at, i-4) || lightRun(at, i+7)) {
			p += 40
		}
	}
	return p
}

func lightRun(at func(int) bool, from int) bool {
	for i := from; i < from+4; i++ {
		if at(i) {
			return false
		}
	}
	return true
}
