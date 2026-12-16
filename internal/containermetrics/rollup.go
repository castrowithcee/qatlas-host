package containermetrics

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"time"
)

// series is the values of one quantity in one hour. A NULL reading, such as the first CPU share, is not in it.
type series []float64

func (s series) add(v sql.NullFloat64) series {
	if v.Valid {
		return append(s, v.Float64)
	}
	return s
}

// stat returns min, mean, max and the 95th percentile by the nearest rank; ok is false without values.
func (s series) stat() (min, avg, max, p95 float64, ok bool) {
	if len(s) == 0 {
		return 0, 0, 0, 0, false
	}
	v := slices.Sorted(slices.Values(s))
	var sum float64
	for _, x := range v {
		sum += x
	}
	return v[0], sum / float64(len(v)), v[len(v)-1], v[int(math.Ceil(0.95*float64(len(v))))-1], true
}

// weighted is a value that stands for n readings.
type weighted struct {
	v float64
	n int
}

// percentile95 returns the 95th percentile of the readings by the nearest rank, 0 without any.
func percentile95(ws []weighted) float64 {
	ws = slices.SortedFunc(slices.Values(ws), func(a, b weighted) int { return cmp.Compare(a.v, b.v) })
	total := 0
	for _, w := range ws {
		total += w.n
	}
	rank := int(math.Ceil(0.95 * float64(total)))
	for _, w := range ws {
		if rank -= w.n; rank <= 0 {
			return w.v
		}
	}
	return 0
}

// key is a container; an hour is a container and the start of the hour.
type key struct{ stack, container string }

type hourKey struct {
	key
	hour int64
}

// bucket is what the readings of one container in one hour add up to.
type bucket struct {
	service     string
	memory, cpu series
	pids        series
	limits      [3]int64 // memory, processes, CPU in thousandths of a core, of the newest reading
	sums        [6]int64 // oom, oom_kill, pids_hits, periods, throttled, throttled_usec
}

// Compact stores the hours that are closed at now and have no row yet, from the readings of the minutes. It can
// run again at any time: an hour that is stored stays as it is, so a clock that stepped back changes nothing.
// After a pause it closes every hour since, as long as the readings are kept.
func (s *Store) Compact(ctx context.Context, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT r.ts, r.stack, r.container, r.service, r.cpu_percent, r.memory, r.pids,
		r.memory_limit, r.pids_limit, r.cpu_limit_milli, r.oom, r.oom_kill, r.pids_hits, r.periods, r.throttled, r.throttled_usec
		FROM `+rawTable+` r WHERE r.ts < ? AND NOT EXISTS (SELECT 1 FROM `+HourTable+` h
			WHERE h.stack = r.stack AND h.container = r.container AND h.hour = r.ts / 3600 * 3600)
		ORDER BY r.ts`, now.UTC().Unix()/hour*hour)
	if err != nil {
		return fmt.Errorf("read container metrics: %w", err)
	}
	buckets := map[hourKey]*bucket{}
	for rows.Next() {
		var ts int64
		var k key
		var service string
		var cpu sql.NullFloat64
		var mem, pids int64
		var lim [3]int64
		var add [6]int64
		if err := rows.Scan(&ts, &k.stack, &k.container, &service, &cpu, &mem, &pids, &lim[0], &lim[1], &lim[2],
			&add[0], &add[1], &add[2], &add[3], &add[4], &add[5]); err != nil {
			_ = rows.Close()
			return err
		}
		b := buckets[hourKey{k, ts / hour * hour}]
		if b == nil {
			b = &bucket{}
			buckets[hourKey{k, ts / hour * hour}] = b
		}
		b.service, b.limits = service, lim
		b.memory = append(b.memory, float64(mem))
		b.pids = append(b.pids, float64(pids))
		b.cpu = b.cpu.add(cpu)
		for i, v := range add {
			b.sums[i] += v
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for k, b := range buckets {
		if err := insertHour(ctx, tx, k, b); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertHour(ctx context.Context, tx *sql.Tx, k hourKey, b *bucket) error {
	mMin, mAvg, mMax, mP95, _ := b.memory.stat()
	pMin, pAvg, pMax, pP95, _ := b.pids.stat()
	var cMin, cAvg, cMax, cP95 any
	if lo, avg, hi, p95, ok := b.cpu.stat(); ok {
		cMin, cAvg, cMax, cP95 = lo, avg, hi, p95
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+HourTable+` (hour, stack, container, service, samples, cpu_samples,
		memory_min, memory_avg, memory_max, memory_p95, cpu_min, cpu_avg, cpu_max, cpu_p95, pids_min, pids_avg, pids_max, pids_p95,
		memory_limit, pids_limit, cpu_limit_milli, oom, oom_kill, pids_hits, periods, throttled, throttled_usec)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		k.hour, k.stack, k.container, b.service, len(b.memory), len(b.cpu),
		int64(mMin), mAvg, int64(mMax), int64(mP95), cMin, cAvg, cMax, cP95, int64(pMin), pAvg, int64(pMax), int64(pP95),
		b.limits[0], b.limits[1], b.limits[2], b.sums[0], b.sums[1], b.sums[2], b.sums[3], b.sums[4], b.sums[5])
	if err != nil {
		return fmt.Errorf("store an hour of container metrics: %w", err)
	}
	return nil
}
