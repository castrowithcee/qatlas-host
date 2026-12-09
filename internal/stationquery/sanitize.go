package stationquery

import (
	"math"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/pairclient"
)

// The bounds of what a host may claim about its load; a value beyond them is left out like one the host does
// not provide.
const (
	maxCores       = 1 << 16
	maxList        = 64
	maxBytes       = 1 << 60
	maxLoad        = 1e6
	maxRate        = 1e12
	maxUptimeSecs  = int64(100 * 365 * 24 * 3600)
	maxPercentFull = 100.0
)

// plausible returns u without what is not plausible: percentages outside 0 to 100, memory that uses more than
// it has, negative or absurd numbers, too long lists. Texts are cleaned.
func plausible(u usage.Usage) control.HostUsageResult {
	out := usage.Usage{Cores: u.Cores, CPUPercent: percent(u.CPUPercent), Load: load(u.Load),
		Memory: memory(u.Memory), Swap: memory(u.Swap), Filesystems: filesystems(u.Filesystems), GPUs: gpus(u.GPUs)}
	if u.Cores < 0 || u.Cores > maxCores {
		out.Cores = 0
	}
	if t := u.UptimeSeconds; t != nil && *t >= 0 && *t <= maxUptimeSecs {
		out.UptimeSeconds = t
	}
	if n := u.Network; n != nil && inRange(n.ReceivedBytesPerSecond, maxRate) && inRange(n.SentBytesPerSecond, maxRate) {
		out.Network = n
	}
	return out
}

func load(l *usage.Load) *usage.Load {
	if l == nil || !inRange(l.One, maxLoad) || !inRange(l.Five, maxLoad) || !inRange(l.Fifteen, maxLoad) {
		return nil
	}
	return l
}

func filesystems(in []usage.Filesystem) (out []usage.Filesystem) {
	for _, f := range in[:min(len(in), maxList)] {
		if f.TotalBytes <= maxBytes && f.UsedBytes <= f.TotalBytes && f.FreeBytes <= f.TotalBytes {
			f.Mount, f.Device, f.Type = pairclient.Clean(f.Mount), pairclient.Clean(f.Device), pairclient.Clean(f.Type)
			out = append(out, f)
		}
	}
	return out
}

func gpus(in []usage.GPU) (out []usage.GPU) {
	for _, g := range in[:min(len(in), maxList)] {
		g.Name, g.UtilizationPercent, g.Memory = pairclient.Clean(g.Name), percent(g.UtilizationPercent), memory(g.Memory)
		out = append(out, g)
	}
	return out
}

func inRange(v, max float64) bool { return !math.IsNaN(v) && v >= 0 && v <= max }

func percent(p *float64) *float64 {
	if p == nil || !inRange(*p, maxPercentFull) {
		return nil
	}
	return p
}

func memory(m *usage.Memory) *usage.Memory {
	if m == nil || m.TotalBytes > maxBytes || m.UsedBytes > m.TotalBytes || m.AvailableBytes > m.TotalBytes {
		return nil
	}
	return m
}
