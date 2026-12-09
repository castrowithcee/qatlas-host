package resourcealert

import (
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// Kinds of subject. Disk, Inodes and Forecast have one subject per mount, Memory and Load one each.
const (
	KindDisk     Kind = "disk"
	KindInodes   Kind = "inodes"
	KindMemory   Kind = "memory"
	KindLoad     Kind = "load"
	KindForecast Kind = "forecast"
)

// Kind is the sort of resource a subject is about.
type Kind string

// reading is one measured value of a subject.
type reading struct {
	Subject Subject
	Value   float64
}

// readings extracts the values of a measurement, in percent, except load as a multiple of the cores. A
// value the measurement lacks is left out, and so is a file system without an inode count for inodes.
func readings(u usage.Usage) []reading {
	var out []reading
	for _, fs := range u.Filesystems {
		if fs.TotalBytes > 0 {
			out = append(out, reading{Subject{KindDisk, fs.Mount}, 100 * float64(fs.UsedBytes) / float64(fs.TotalBytes)})
		}
		if fs.InodesTotal > 0 {
			out = append(out, reading{Subject{KindInodes, fs.Mount}, 100 * float64(fs.InodesUsed) / float64(fs.InodesTotal)})
		}
	}
	if m := u.Memory; m != nil && m.TotalBytes > 0 {
		used, total := float64(m.UsedBytes), float64(m.TotalBytes)
		if s := u.Swap; s != nil {
			used, total = used+float64(s.UsedBytes), total+float64(s.TotalBytes)
		}
		out = append(out, reading{Subject{Kind: KindMemory}, 100 * used / total})
	}
	if u.Load != nil && u.Cores > 0 {
		out = append(out, reading{Subject{Kind: KindLoad}, u.Load.One / float64(u.Cores)})
	}
	return out
}

func (s Settings) rule(k Kind) Rule {
	switch k {
	case KindDisk:
		return s.Disk
	case KindInodes:
		return s.Inodes
	case KindMemory:
		return s.Memory
	}
	return s.Load
}
