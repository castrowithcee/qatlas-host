// Package loadrules holds the thresholds with which a measured need is weighed against what a server has. The
// comparison of a restore and the preview of a move of stacks share them.
package loadrules

import "fmt"

// The thresholds, as a share of what the server has. Above tight the need fits with little room, above over it may
// not fit: the system and the work itself need room beside the load.
const (
	tight = 0.7
	over  = 0.9
	// diskTight is the share of the free space above which the data nearly fills it.
	diskTight = 0.8
)

// Verdict is how a need stands against what there is.
type Verdict int

// The verdicts.
const (
	Fits Verdict = iota
	Tight
	Over
)

func judge(need, tightAt, overAt float64) Verdict {
	switch {
	case need > overAt:
		return Over
	case need > tightAt:
		return Tight
	}
	return Fits
}

// Memory weighs a peak of memory against the memory of a server, both in bytes.
func Memory(peak, have float64) Verdict { return judge(peak, tight*have, over*have) }

// CPU weighs a peak of CPU load against the cores of a server.
func CPU(peak, cores float64) Verdict { return judge(peak, over*cores, cores) }

// Disk weighs data against the free space of a file system, both in bytes.
func Disk(need, free float64) Verdict { return judge(need, diskTight*free, free) }

// Size is b bytes as a person reads it.
func Size(b float64) string {
	const unit = 1 << 30
	if b < unit {
		return fmt.Sprintf("%.0f MiB", b/(1<<20))
	}
	return fmt.Sprintf("%.1f GiB", b/unit)
}
