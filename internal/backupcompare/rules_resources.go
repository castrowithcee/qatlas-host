package backupcompare

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// The thresholds of the resource rules, as a share of what this server has. Above tight the finding is a note, above
// over a possible conflict: the system and the restore itself need room beside the load.
const (
	tight = 0.7
	over  = 0.9
	// diskTight is the share of the free space above which the data of the snapshot nearly fills it.
	diskTight = 0.8
	// maxStacksShown bounds the findings about single stacks.
	maxStacksShown = 10
)

func gib(b float64) string {
	const unit = 1 << 30
	if b < unit {
		return fmt.Sprintf("%.0f MiB", b/(1<<20))
	}
	return fmt.Sprintf("%.1f GiB", b/unit)
}

func windowDays(l *hostdescription.Load) int {
	return max(1, int(math.Ceil(l.Until.Sub(l.Since).Hours()/24)))
}

func memoryRule(c *collector, old, here hostdescription.Description) {
	if here.Hardware.MemoryBytes == nil {
		return
	}
	have := float64(*here.Hardware.MemoryBytes)
	l := old.Needs.Host
	if l == nil || l.MemoryBytes == nil {
		if old.Hardware.MemoryBytes != nil && *old.Hardware.MemoryBytes > *here.Hardware.MemoryBytes {
			c.info("memory-unknown", "memory", "Check the real need of the stacks before you rely on the size.",
				"The snapshot has no memory history and the old server had %s, this one has %s: the size alone says little about the need.",
				gib(float64(*old.Hardware.MemoryBytes)), gib(have))
		}
		return
	}
	peak, days := l.MemoryBytes.Peak, windowDays(l)
	switch {
	case peak > over*have:
		c.conflict("memory", "memory", "Add memory or swap, or start fewer stacks at the same time.",
			"Peak memory was %s in %d days, this server has %s: it may not be enough.", gib(peak), days, gib(have))
	case peak > tight*have:
		c.info("memory-tight", "memory", "Watch the memory after the restore.",
			"Peak memory was %s in %d days, this server has %s: it fits with little room.", gib(peak), days, gib(have))
	default:
		c.fit("memory: peak %s in %d days, this server has %s", gib(peak), days, gib(have))
	}
}

func swapRule(c *collector, old, here hostdescription.Description) {
	l := old.Needs.Host
	if l == nil || l.SwapBytes == nil || here.Hardware.SwapBytes == nil || l.SwapBytes.Peak <= float64(*here.Hardware.SwapBytes) {
		return
	}
	c.info("swap", "memory", "Add swap if the stacks run into the limit of memory.",
		"Swap use peaked at %s, this server has %s of swap.", gib(l.SwapBytes.Peak), gib(float64(*here.Hardware.SwapBytes)))
}

func cpuRule(c *collector, old, here hostdescription.Description) {
	l := old.Needs.Host
	if l == nil || l.CPUCores == nil || here.Hardware.CPU == nil || here.Hardware.CPU.Cores == 0 {
		return
	}
	peak, cores := l.CPUCores.Peak, float64(here.Hardware.CPU.Cores)
	switch {
	case peak > cores:
		c.conflict("cpu", "cpu", "Expect slower work at peak, or choose a server with more cores.",
			"Peak CPU load was %.1f cores in %d days, this server has %.0f: it may be too slow at peak.", peak, windowDays(l), cores)
	case peak > over*cores:
		c.info("cpu-tight", "cpu", "", "Peak CPU load was %.1f cores in %d days, this server has %.0f: it fits with little room.", peak, windowDays(l), cores)
	default:
		c.fit("cpu: peak %.1f cores in %d days, this server has %.0f", peak, windowDays(l), cores)
	}
}

// stackRule looks at each stack alone: one that needs more than the whole server cannot run here, whatever the others do.
func stackRule(c *collector, old, here hostdescription.Description) {
	shown := 0
	for _, s := range old.Needs.Stacks {
		var why string
		switch {
		case s.MemoryBytes != nil && here.Hardware.MemoryBytes != nil && s.MemoryBytes.Peak > float64(*here.Hardware.MemoryBytes):
			why = fmt.Sprintf("memory peaked at %s, this server has %s", gib(s.MemoryBytes.Peak), gib(float64(*here.Hardware.MemoryBytes)))
		case s.CPUCores != nil && here.Hardware.CPU != nil && here.Hardware.CPU.Cores > 0 && s.CPUCores.Peak > float64(here.Hardware.CPU.Cores):
			why = fmt.Sprintf("CPU load peaked at %.1f cores, this server has %d", s.CPUCores.Peak, here.Hardware.CPU.Cores)
		}
		if why == "" {
			continue
		}
		if shown++; shown > maxStacksShown {
			break
		}
		c.conflict("stack-load", "stacks", "Restore the stack only to a server of this size if you accept that it runs slowly or is stopped.",
			"The stack %s of the engine %s alone needs more than this server has: %s.", s.Stack, s.Engine, why)
	}
}

// diskRule sums the saved data per file system, the volumes at the data root of the Docker engine of this server.
func diskRule(c *collector, old, here hostdescription.Description) {
	mounts := slices.SortedFunc(slices.Values(here.Hardware.Filesystems), func(a, b hostdescription.Filesystem) int {
		return len(b.Mount) - len(a.Mount)
	})
	if len(mounts) == 0 {
		return
	}
	need := map[string]int64{}
	add := func(p string, n int64) {
		for _, m := range mounts {
			if strings.HasPrefix(p, strings.TrimSuffix(m.Mount, "/")+"/") || p == m.Mount || m.Mount == "/" {
				need[m.Mount] += n
				return
			}
		}
	}
	for _, s := range old.Needs.Paths {
		add(path.Clean("/"+s.Name), s.Bytes)
	}
	volumes := path.Join(dataRoot(here), "volumes")
	for _, s := range old.Needs.Volumes {
		add(volumes, s.Bytes)
	}
	for _, m := range mounts {
		n, free := float64(need[m.Mount]), float64(m.FreeBytes)
		switch {
		case n == 0:
		case n > free:
			c.conflict("disk", "disk", "Free space on "+m.Mount+", add a disk or restore less.",
				"The saved data for %s is up to %s, this server has %s free there: it may not fit.", m.Mount, gib(n), gib(free))
		case n > diskTight*free:
			c.info("disk-tight", "disk", "Free some space before the restore.",
				"The saved data for %s is up to %s, this server has %s free there: it nearly fills it.", m.Mount, gib(n), gib(free))
		default:
			c.fit("disk %s: up to %s saved, %s free", m.Mount, gib(n), gib(free))
		}
	}
}

// dataRoot is the data folder of the system engine of this server.
func dataRoot(d hostdescription.Description) string {
	for _, e := range d.Software.Engines {
		if e.ID == "system" && e.DataRoot != "" {
			return path.Clean("/" + e.DataRoot)
		}
	}
	return "/var/lib/docker"
}
