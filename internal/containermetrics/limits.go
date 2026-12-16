package containermetrics

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"
)

// Resource is a quantity of a container that a limit bounds.
type Resource string

// The resources with a limit.
const (
	Memory    Resource = "memory"
	Processes Resource = "processes"
	CPU       Resource = "cpu"
)

// The rules of the assessment. They are fixed on purpose: a person does not tune them.
const (
	// A container is near a limit when its values stayed at 80 % of the limit or more for nearLasting in a row.
	// A gap between two readings of more than maxGap ends such a stretch.
	nearLasting = 10 * time.Minute
	maxGap      = 3 * time.Minute
	// The assessment looks at the last nearWindow; a container counts as running when its newest reading is at
	// most runningAge old.
	nearWindow = 24 * time.Hour
	runningAge = 10 * time.Minute
	// The suggestion looks at the whole stored history up to suggestWindow.
	suggestWindow = 30 * 24 * time.Hour
	// A limit has bounded the container already at 95 % of it, or when the CPU waited in 10 % of the periods.
	boundedPeak     = 95
	boundedThrottle = 10
)

// factors are the multiples of the peak that a suggestion starts from: without and with a limit that has bounded
// the container already.
var factors = map[Resource][2]float64{Memory: {1.5, 2}, Processes: {3, 4}, CPU: {1.5, 2}}

// Suggestion is a limit to set. Value is in the unit of the resource: bytes, a number of processes, percent of one
// core (100 is one core). Preliminary is set with less than a day of history behind it.
type Suggestion struct {
	Resource    Resource
	Value       float64
	Preliminary bool
}

// Near is a resource of a container that runs near its limit. Peak and Limit are in the unit of Suggestion.Value,
// Percent is Peak in percent of Limit, Hits counts the processes the limit refused under the limit that is set
// now, Last is the last reading at 80 % of the limit or more. Immediate is set when a refused process alone makes
// the finding.
type Near struct {
	Resource    Resource
	Peak, Limit float64
	Percent     float64
	Hits        int64
	Last        time.Time
	Immediate   bool
	Suggestion  Suggestion
}

// ContainerLimits is a running container with the resources near their limit and the ones without any: only
// memory and processes, as a CPU without a limit only shares the cores.
type ContainerLimits struct {
	Stack, Container, Service string
	Near                      []Near
	Missing                   []Suggestion
}

// minute is one reading of a container.
type minute struct {
	ts                                     int64
	memory, pids                           int64
	cpu                                    sql.NullFloat64
	memoryLimit, pidsLimit, cpuMilli, hits int64
}

// reading is a value of one resource at one time; hits are the refused processes of that reading under the limit
// that is set now.
type reading struct {
	ts   int64
	v    float64
	hits int64
}

// Limits assesses every running container from the readings of the last 24 hours against the limit that is set
// now, the one of its newest reading, and suggests limits from the history of up to 30 days. The result is
// ordered by stack and container, and lists only containers with something to say.
func (s *Store) Limits(ctx context.Context, now time.Time) ([]ContainerLimits, error) {
	sums, err := s.Read(ctx, "", now.Add(-suggestWindow), now.Add(time.Minute))
	if err != nil {
		return nil, err
	}
	rows, err := s.recent(ctx, now)
	if err != nil {
		return nil, err
	}
	var out []ContainerLimits
	for _, sum := range sums {
		if c := assess(rows[key{sum.Stack, sum.Container}], sum, now); len(c.Near)+len(c.Missing) > 0 {
			out = append(out, c)
		}
	}
	return out, nil
}

// recent reads the minutes of the last nearWindow, oldest first for each container.
func (s *Store) recent(ctx context.Context, now time.Time) (map[key][]minute, error) {
	rs, err := s.db.QueryContext(ctx, `SELECT ts, stack, container, memory, pids, cpu_percent, memory_limit, pids_limit, cpu_limit_milli, pids_hits
		FROM `+rawTable+` WHERE ts >= ? AND ts <= ? ORDER BY ts`, now.Add(-nearWindow).Unix(), now.Add(time.Minute).Unix())
	if err != nil {
		return nil, fmt.Errorf("read container metrics: %w", err)
	}
	defer rs.Close()
	out := map[key][]minute{}
	for rs.Next() {
		var m minute
		var k key
		if err := rs.Scan(&m.ts, &k.stack, &k.container, &m.memory, &m.pids, &m.cpu, &m.memoryLimit, &m.pidsLimit, &m.cpuMilli, &m.hits); err != nil {
			return nil, err
		}
		out[k] = append(out[k], m)
	}
	return out, rs.Err()
}

// assess is the assessment of one container: rows are its minutes of the last 24 hours, oldest first, sum its
// history. A container that does not run has nothing to say.
func assess(rows []minute, sum Summary, now time.Time) ContainerLimits {
	out := ContainerLimits{Stack: sum.Stack, Container: sum.Container, Service: sum.Service}
	if len(rows) == 0 || now.Sub(time.Unix(rows[len(rows)-1].ts, 0)) > runningAge {
		return out
	}
	last := rows[len(rows)-1]
	limits := map[Resource]float64{Memory: float64(last.memoryLimit), Processes: float64(last.pidsLimit), CPU: float64(last.cpuMilli) / 10}
	for _, res := range []Resource{Memory, Processes, CPU} {
		limit := limits[res]
		sug := suggest(res, sum, limit, now)
		if limit == 0 {
			if res != CPU {
				out.Missing = append(out.Missing, sug)
			}
			continue
		}
		if n, ok := nearLimit(res, points(rows, res, limit), limit); ok {
			n.Suggestion = sug
			out.Near = append(out.Near, n)
		}
	}
	return out
}

// points returns the values of one resource; a reading without a CPU value, such as the first, is left out.
func points(rows []minute, res Resource, limit float64) []reading {
	var out []reading
	for _, m := range rows {
		switch res {
		case Memory:
			out = append(out, reading{ts: m.ts, v: float64(m.memory)})
		case Processes:
			p := reading{ts: m.ts, v: float64(m.pids)}
			if float64(m.pidsLimit) == limit { // a refusal under another limit says nothing about this one
				p.hits = m.hits
			}
			out = append(out, p)
		case CPU:
			if m.cpu.Valid {
				out = append(out, reading{ts: m.ts, v: m.cpu.Float64})
			}
		}
	}
	return out
}

// nearLimit finds out whether the values stayed at 80 % of the limit or more for ten minutes in a row, or, for
// processes, whether the limit refused one.
func nearLimit(res Resource, pts []reading, limit float64) (Near, bool) {
	n := Near{Resource: res, Limit: limit}
	var last, hitAt, start, prev int64
	start = -1
	lasting := false
	for _, p := range pts {
		n.Peak, n.Hits = max(n.Peak, p.v), n.Hits+p.hits
		if p.hits > 0 {
			hitAt = p.ts
		}
		if p.v*5 < limit*4 {
			start = -1
			continue
		}
		if start < 0 || time.Duration(p.ts-prev)*time.Second > maxGap {
			start = p.ts
		}
		prev, last = p.ts, p.ts
		lasting = lasting || time.Duration(p.ts-start)*time.Second >= nearLasting
	}
	n.Immediate = n.Hits > 0
	if !lasting && !n.Immediate {
		return Near{}, false
	}
	n.Percent = n.Peak / limit * 100
	n.Last = time.Unix(max(last, hitAt), 0).UTC()
	return n, true
}

// suggest is the limit to set for a resource, from the peak of the whole history: a multiple of the peak, and a
// larger one when the limit has bounded the container already, rounded up to a value that reads well. Next to a
// limit it is always higher than that limit.
func suggest(res Resource, sum Summary, limit float64, now time.Time) Suggestion {
	var peak float64
	var bounded bool
	c := sum.Counters
	switch res {
	case Memory:
		peak, bounded = sum.Memory.Max, c.OOM > 0
	case Processes:
		peak, bounded = sum.Pids.Max, c.PidsHits > 0
	case CPU:
		peak, bounded = sum.CPU.Max, c.Periods > 0 && c.Throttled*100 >= c.Periods*boundedThrottle
	}
	bounded = bounded || limit > 0 && peak*100 >= limit*boundedPeak
	f := factors[res][0]
	if bounded {
		f = factors[res][1]
	}
	v := roundUp(res, peak*f)
	if limit > 0 && v <= limit {
		v = roundUp(res, limit+1)
	}
	return Suggestion{Resource: res, Value: v, Preliminary: sum.Oldest.IsZero() || now.Sub(sum.Oldest) < nearWindow}
}

const mib = 1 << 20

// roundUp rounds to the next step of a value that reads well: memory in steps of 64, 128 or 256 MiB and then
// whole GiB by size, processes in steps of 50 and then 100, CPU in steps of a quarter core. Never below one step.
func roundUp(res Resource, v float64) float64 {
	step := 25.0
	switch res {
	case Memory:
		switch m := v / mib; {
		case m <= 1024:
			step = 64 * mib
		case m <= 2048:
			step = 128 * mib
		case m <= 8192:
			step = 256 * mib
		default:
			step = 1024 * mib
		}
	case Processes:
		step = 50
		if v > 500 {
			step = 100
		}
	}
	return math.Max(1, math.Ceil(v/step)) * step
}
