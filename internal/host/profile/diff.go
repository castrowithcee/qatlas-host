package profile

import "strings"

// maxDiffCells bounds the table of Diff; beyond it the changed part is shown as removed and added as a whole.
const maxDiffCells = 1 << 22

// Diff compares two profiles line by line. Each line of the result starts with "-" for a line of old only, "+" for a
// line of new only or " " for a line of both. The same text gives nil.
func Diff(old, new []byte) []string {
	if string(old) == string(new) {
		return nil
	}
	a, b := diffLines(old), diffLines(new)
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	var out []string
	add := func(mark string, lines ...string) {
		for _, l := range lines {
			out = append(out, mark+l)
		}
	}
	add(" ", a[:head]...)
	diffMiddle(a[head:len(a)-tail], b[head:len(b)-tail], add)
	add(" ", a[len(a)-tail:]...)
	return out
}

func diffLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// diffMiddle walks the longest common subsequence of a and b.
func diffMiddle(a, b []string, add func(string, ...string)) {
	if (len(a)+1)*(len(b)+1) > maxDiffCells {
		add("-", a...)
		add("+", b...)
		return
	}
	// common[i][j] is the length of the longest common subsequence of a[i:] and b[j:].
	common := make([][]int32, len(a)+1)
	for i := range common {
		common[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			add(" ", a[i])
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			add("-", a[i])
			i++
		default:
			add("+", b[j])
			j++
		}
	}
	add("-", a[i:]...)
	add("+", b[j:]...)
}
