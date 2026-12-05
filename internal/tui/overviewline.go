package tui

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The longest live line in cells and the width below which a line is not drawn. A cell draws two measurements
// in Unicode and one in ASCII, so the buffer keeps enough for the Unicode case.
const (
	lineMaxCells = 30
	lineMinCells = 8
	lineKeep     = 2 * lineMaxCells
)

// lineState holds the last measurements of each value, oldest first, for one visit of the overview.
type lineState map[string][]float64

func (l lineState) put(key string, v float64) {
	s := append(l[key], v)
	l[key] = s[max(len(s)-lineKeep, 0):]
}

// record adds one measurement of the stream or of a single read.
func (l lineState) record(r control.HostUsageResult) {
	if r.CPUPercent != nil {
		l.put("cpu", *r.CPUPercent)
	}
	if r.Load != nil {
		l.put("load", r.Load.One)
	}
	if r.Memory != nil {
		l.put("memory", float64(r.Memory.UsedBytes))
	}
	if r.Swap != nil {
		l.put("swap", float64(r.Swap.UsedBytes))
	}
	for _, fs := range r.Filesystems {
		l.put("fs:"+fs.Mount, float64(fs.UsedBytes))
	}
}
