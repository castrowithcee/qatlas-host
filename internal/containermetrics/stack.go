package containermetrics

import (
	"context"
	"time"
)

// Peak is the highest and the 95th percentile value of a quantity over a period.
type Peak struct{ Max, P95 float64 }

// Total is a stack over a period: at each point in time the values of its containers are added, and the peak and
// the 95th percentile are those of the sums, not the sum of the peaks of the containers, which happen at
// different times. Hourly is set when the period reaches into the hours: such a point adds the highest value
// (the 95th percentile) of each container within its hour, so the values are an upper bound. Oldest is the
// start of the oldest value in the period, zero without any; an hour that the period begins in counts from
// the start of the period.
type Total struct {
	Memory, CPU, Pids Peak
	Hourly            bool
	Oldest            time.Time
}

// point is one point in time, a minute or an hour, which the minutes and the hours do not share.
type point struct {
	at     int64
	hourly bool
}

// level is the sum of the containers at one point; n and cn weigh the sums of the percentiles by the readings
// behind them (the most any container has), cn only the readings with a CPU value.
type level struct {
	n, cn                      int
	mem, memP, cpu, cpuP, pids float64
	pidsP                      float64
	hasCPU                     bool
}

// summaries are the containers of a read with the sums over the containers at each point in time.
type summaries struct {
	by     map[key]*summary
	series map[point]*level
	oldest int64
}

func newSummaries() *summaries {
	return &summaries{by: map[key]*summary{}, series: map[point]*level{}, oldest: -1}
}

// point adds the maximum and the 95th percentile of one container at one point to the sum of that point.
func (m *summaries) point(at int64, hourly bool, n, cn int, mem, memP, cpu, cpuP float64, hasCPU bool, pids, pidsP float64) {
	if m.oldest < 0 || at < m.oldest {
		m.oldest = at
	}
	l := m.series[point{at, hourly}]
	if l == nil {
		l = &level{}
		m.series[point{at, hourly}] = l
	}
	l.n, l.cn = max(l.n, n), max(l.cn, cn)
	l.mem, l.memP, l.pids, l.pidsP = l.mem+mem, l.memP+memP, l.pids+pids, l.pidsP+pidsP
	if hasCPU {
		l.cpu, l.cpuP, l.hasCPU = l.cpu+cpu, l.cpuP+cpuP, true
	}
}

func (m *summaries) total() Total {
	var t Total
	var mem, cpu, pids []weighted
	for p, l := range m.series {
		t.Hourly = t.Hourly || p.hourly
		t.Memory.Max, t.Pids.Max = max(t.Memory.Max, l.mem), max(t.Pids.Max, l.pids)
		mem, pids = append(mem, weighted{l.memP, l.n}), append(pids, weighted{l.pidsP, l.n})
		if l.hasCPU {
			t.CPU.Max = max(t.CPU.Max, l.cpu)
			cpu = append(cpu, weighted{l.cpuP, l.cn})
		}
	}
	t.Memory.P95, t.CPU.P95, t.Pids.P95 = percentile95(mem), percentile95(cpu), percentile95(pids)
	if m.oldest >= 0 {
		t.Oldest = time.Unix(m.oldest, 0).UTC()
	}
	return t
}

// ReadStack is Read with the total of the stack, as described at Total. A stack without a reading in the period
// has no containers and a zero Total.
func (s *Store) ReadStack(ctx context.Context, stack string, from, to time.Time) ([]Summary, Total, error) {
	m, err := s.read(ctx, stack, from, to)
	if err != nil {
		return nil, Total{}, err
	}
	return m.list(), m.total(), nil
}
