package usage

import "github.com/castrowithcee/qatlas-kit/hostmetrics"

// Network is the traffic of the real network interfaces in bytes per second since the previous measurement.
type Network struct {
	ReceivedBytesPerSecond float64 `json:"received_bytes_per_second"`
	SentBytesPerSecond     float64 `json:"sent_bytes_per_second"`
}

// GPU is one graphics processor; a value it does not report is absent.
type GPU struct {
	Name               string   `json:"name"`
	UtilizationPercent *float64 `json:"utilization_percent,omitempty"`
	Memory             *Memory  `json:"memory,omitempty"`
}

// SetMetrics takes network and GPUs from a measurement of the kit; it leaves every other value alone.
func (u *Usage) SetMetrics(s hostmetrics.Snapshot) {
	u.Network, u.GPUs = nil, nil
	if s.Network.Available {
		u.Network = &Network{ReceivedBytesPerSecond: s.Network.ReceivedPerSecond, SentBytesPerSecond: s.Network.SentPerSecond}
	}
	for _, g := range s.GPUs {
		out := GPU{Name: g.Name}
		if g.Utilization.Available {
			p := g.Utilization.Percent
			out.UtilizationPercent = &p
		}
		if m := g.Memory; m.Available {
			out.Memory = &Memory{TotalBytes: m.Total, UsedBytes: m.Used, AvailableBytes: m.Total - min(m.Used, m.Total)}
		}
		u.GPUs = append(u.GPUs, out)
	}
}
