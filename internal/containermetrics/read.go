package containermetrics

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// Stat is the minimum, mean, maximum and 95th percentile of one quantity over a period. Count is the number of
// readings behind it, 0 when there is none.
type Stat struct {
	Min, Avg, Max, P95 float64
	Count              int
}

// Counters are the sums of the increments of the counters of the cgroup: kills and events of the memory limit,
// processes refused by the limit, periods of the CPU limit, the periods in which the container had to wait and
// the time it waited in microseconds.
type Counters struct {
	OOM, OOMKill, PidsHits, Periods, Throttled, ThrottledMicros int64
}

// Summary is one container over a period. Memory is in bytes without the page cache, CPU in percent of one core
// (100 is one core), Pids a number of processes. The limits are those of the newest reading; 0 means none.
type Summary struct {
	Stack, Container, Service string
	Samples                   int
	Memory, CPU, Pids         Stat
	MemoryLimit, PidsLimit    int64
	CPULimitMilli             int64
	Counters                  Counters
	// Oldest is the start of the oldest reading of the container in the period.
	Oldest time.Time
}

// acc collects one quantity from hours and minutes. The mean is exact; for the 95th percentile an hour counts with
// its own percentile for all of its readings, so it is exact only over minutes.
type acc struct {
	n        int
	sum      float64
	min, max float64
	high     []weighted
}

func (a *acc) add(n int, min, avg, max, p95 float64) {
	if n == 0 {
		return
	}
	if a.n == 0 || min < a.min {
		a.min = min
	}
	if a.n == 0 || max > a.max {
		a.max = max
	}
	a.n += n
	a.sum += avg * float64(n)
	a.high = append(a.high, weighted{p95, n})
}

func (a *acc) addMinute(v float64) { a.add(1, v, v, v, v) }

func (a *acc) stat() Stat {
	if a.n == 0 {
		return Stat{}
	}
	return Stat{Min: a.min, Avg: a.sum / float64(a.n), Max: a.max, P95: percentile95(a.high), Count: a.n}
}

type summary struct {
	Summary
	newest      int64
	mem, cpu, p acc
}

// Read returns each container of the stack over the period from (included) to to (excluded), ordered by
// container name; an empty stack means every stack. It uses the readings of the minutes as far back as they are
// kept and the stored hours before that; such an hour counts whole when the period begins in it. A container
// without a reading in the period is not listed.
func (s *Store) Read(ctx context.Context, stack string, from, to time.Time) ([]Summary, error) {
	out, _, err := s.ReadStack(ctx, stack, from, to)
	return out, err
}

func (s *Store) read(ctx context.Context, stack string, from, to time.Time) (*summaries, error) {
	f, t := from.UTC().Unix(), to.UTC().Unix()
	// From this hour on every reading of a minute is still there.
	var first int64
	if err := s.db.QueryRowContext(ctx, "SELECT COALESCE(MIN(ts), ?) FROM "+rawTable, t).Scan(&first); err != nil {
		return nil, fmt.Errorf("read container metrics: %w", err)
	}
	whole := (first + hour - 1) / hour * hour
	by := newSummaries()
	if err := s.readHours(ctx, by, stack, f, min(t, whole)); err != nil {
		return nil, err
	}
	if err := s.readMinutes(ctx, by, stack, f, t, whole); err != nil {
		return nil, err
	}
	return by, nil
}

// list returns the containers ordered by stack and container name.
func (m *summaries) list() []Summary {
	out := make([]Summary, 0, len(m.by))
	for _, x := range m.by {
		x.Memory, x.CPU, x.Pids = x.mem.stat(), x.cpu.stat(), x.p.stat()
		out = append(out, x.Summary)
	}
	slices.SortFunc(out, func(a, b Summary) int {
		return cmp.Or(cmp.Compare(a.Stack, b.Stack), cmp.Compare(a.Container, b.Container))
	})
	return out
}

func (m *summaries) get(stack, container string) *summary {
	k := key{stack, container}
	if m.by[k] == nil {
		m.by[k] = &summary{Summary: Summary{Stack: stack, Container: container}}
	}
	return m.by[k]
}

// filter is the condition and the argument that select a stack; col names the column.
func filter(col, stack string) (string, []any) {
	if stack == "" {
		return "", nil
	}
	return " AND " + col + " = ?", []any{stack}
}

func (s *Store) readHours(ctx context.Context, by *summaries, stack string, from, to int64) error {
	where, args := filter("stack", stack)
	rows, err := s.db.QueryContext(ctx, `SELECT hour, stack, container, service, samples, cpu_samples,
		memory_min, memory_avg, memory_max, memory_p95, cpu_min, cpu_avg, cpu_max, cpu_p95, pids_min, pids_avg, pids_max, pids_p95,
		memory_limit, pids_limit, cpu_limit_milli, oom, oom_kill, pids_hits, periods, throttled, throttled_usec
		FROM `+HourTable+` WHERE hour >= ? AND hour < ?`+where, append([]any{from / hour * hour, to}, args...)...)
	if err != nil {
		return fmt.Errorf("read container metrics: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var h, n, cn int64
		var st, c, service string
		var m, p [4]float64
		var cpu [4]sql.NullFloat64
		var lim [3]int64
		var sum [6]int64
		if err := rows.Scan(&h, &st, &c, &service, &n, &cn, &m[0], &m[1], &m[2], &m[3], &cpu[0], &cpu[1], &cpu[2], &cpu[3],
			&p[0], &p[1], &p[2], &p[3], &lim[0], &lim[1], &lim[2], &sum[0], &sum[1], &sum[2], &sum[3], &sum[4], &sum[5]); err != nil {
			return err
		}
		x := by.get(st, c)
		x.Samples += int(n)
		x.seen(max(h, from))
		x.mem.add(int(n), m[0], m[1], m[2], m[3])
		x.p.add(int(n), p[0], p[1], p[2], p[3])
		if cpu[0].Valid {
			x.cpu.add(int(cn), cpu[0].Float64, cpu[1].Float64, cpu[2].Float64, cpu[3].Float64)
		}
		by.point(max(h, from), true, int(n), int(cn), m[2], m[3], cpu[2].Float64, cpu[3].Float64, cpu[0].Valid, p[2], p[3])
		x.take(h+hour-1, service, lim, sum)
	}
	return rows.Err()
}

func (s *Store) readMinutes(ctx context.Context, by *summaries, stack string, from, to, whole int64) error {
	where, args := filter("r.stack", stack)
	rows, err := s.db.QueryContext(ctx, `SELECT r.ts, r.stack, r.container, r.service, r.cpu_percent, r.memory, r.pids,
		r.memory_limit, r.pids_limit, r.cpu_limit_milli, r.oom, r.oom_kill, r.pids_hits, r.periods, r.throttled, r.throttled_usec
		FROM `+rawTable+` r WHERE r.ts >= ? AND r.ts < ?`+where+` AND (r.ts >= ? OR NOT EXISTS (SELECT 1 FROM `+HourTable+` h
			WHERE h.stack = r.stack AND h.container = r.container AND h.hour = r.ts / 3600 * 3600)) ORDER BY r.ts`,
		append(append([]any{from, to}, args...), whole)...)
	if err != nil {
		return fmt.Errorf("read container metrics: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ts, mem, pids int64
		var st, c, service string
		var cpu sql.NullFloat64
		var lim [3]int64
		var sum [6]int64
		if err := rows.Scan(&ts, &st, &c, &service, &cpu, &mem, &pids, &lim[0], &lim[1], &lim[2],
			&sum[0], &sum[1], &sum[2], &sum[3], &sum[4], &sum[5]); err != nil {
			return err
		}
		x := by.get(st, c)
		x.Samples++
		x.seen(ts)
		x.mem.addMinute(float64(mem))
		x.p.addMinute(float64(pids))
		if cpu.Valid {
			x.cpu.addMinute(cpu.Float64)
		}
		by.point(ts, false, 1, 1, float64(mem), float64(mem), cpu.Float64, cpu.Float64, cpu.Valid, float64(pids), float64(pids))
		x.take(ts, service, lim, sum)
	}
	return rows.Err()
}

// seen keeps the start of the oldest reading.
func (x *summary) seen(at int64) {
	if t := time.Unix(at, 0).UTC(); x.Oldest.IsZero() || t.Before(x.Oldest) {
		x.Oldest = t
	}
}

// take adds the counters and keeps service and limits of the newest reading.
func (x *summary) take(at int64, service string, lim [3]int64, sum [6]int64) {
	if at >= x.newest {
		x.newest, x.Service = at, service
		x.MemoryLimit, x.PidsLimit, x.CPULimitMilli = lim[0], lim[1], lim[2]
	}
	c := &x.Counters
	c.OOM, c.OOMKill, c.PidsHits = c.OOM+sum[0], c.OOMKill+sum[1], c.PidsHits+sum[2]
	c.Periods, c.Throttled, c.ThrottledMicros = c.Periods+sum[3], c.Throttled+sum[4], c.ThrottledMicros+sum[5]
}
