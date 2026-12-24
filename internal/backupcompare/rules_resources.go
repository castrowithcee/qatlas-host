package backupcompare

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/loadrules"
)

// maxStacksShown bounds the findings about single stacks.
const maxStacksShown = 10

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
				loadrules.Size(float64(*old.Hardware.MemoryBytes)), loadrules.Size(have))
		}
		return
	}
	peak, days := l.MemoryBytes.Peak, windowDays(l)
	switch loadrules.Memory(peak, have) {
	case loadrules.Over:
		c.conflict("memory", "memory", "Add memory or swap, or start fewer stacks at the same time.",
			"Peak memory was %s in %d days, this server has %s: it may not be enough.", loadrules.Size(peak), days, loadrules.Size(have))
	case loadrules.Tight:
		c.info("memory-tight", "memory", "Watch the memory after the restore.",
			"Peak memory was %s in %d days, this server has %s: it fits with little room.", loadrules.Size(peak), days, loadrules.Size(have))
	default:
		c.fit("memory: peak %s in %d days, this server has %s", loadrules.Size(peak), days, loadrules.Size(have))
	}
}

func swapRule(c *collector, old, here hostdescription.Description) {
	l := old.Needs.Host
	if l == nil || l.SwapBytes == nil || here.Hardware.SwapBytes == nil || l.SwapBytes.Peak <= float64(*here.Hardware.SwapBytes) {
		return
	}
	c.info("swap", "memory", "Add swap if the stacks run into the limit of memory.",
		"Swap use peaked at %s, this server has %s of swap.", loadrules.Size(l.SwapBytes.Peak), loadrules.Size(float64(*here.Hardware.SwapBytes)))
}

func cpuRule(c *collector, old, here hostdescription.Description) {
	l := old.Needs.Host
	if l == nil || l.CPUCores == nil || here.Hardware.CPU == nil || here.Hardware.CPU.Cores == 0 {
		return
	}
	peak, cores := l.CPUCores.Peak, float64(here.Hardware.CPU.Cores)
	switch loadrules.CPU(peak, cores) {
	case loadrules.Over:
		c.conflict("cpu", "cpu", "Expect slower work at peak, or choose a server with more cores.",
			"Peak CPU load was %.1f cores in %d days, this server has %.0f: it may be too slow at peak.", peak, windowDays(l), cores)
	case loadrules.Tight:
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
			why = fmt.Sprintf("memory peaked at %s, this server has %s", loadrules.Size(s.MemoryBytes.Peak), loadrules.Size(float64(*here.Hardware.MemoryBytes)))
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
		switch v := loadrules.Disk(n, free); {
		case n == 0:
		case v == loadrules.Over:
			c.conflict("disk", "disk", "Free space on "+m.Mount+", add a disk or restore less.",
				"The saved data for %s is up to %s, this server has %s free there: it may not fit.", m.Mount, loadrules.Size(n), loadrules.Size(free))
		case v == loadrules.Tight:
			c.info("disk-tight", "disk", "Free some space before the restore.",
				"The saved data for %s is up to %s, this server has %s free there: it nearly fills it.", m.Mount, loadrules.Size(n), loadrules.Size(free))
		default:
			c.fit("disk %s: up to %s saved, %s free", m.Mount, loadrules.Size(n), loadrules.Size(free))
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
