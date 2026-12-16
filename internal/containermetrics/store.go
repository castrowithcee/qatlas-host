// Package containermetrics keeps the history of the resources of the containers in the runtime database: one
// row per container and minute, and for each closed hour one row with the minimum, mean, maximum and 95th
// percentile of memory, CPU and processes, the limits and the sums of the counters of the cgroup. A container
// is named by its stack and its name, not its ID, so the history survives a recreate at a deployment. The
// counters of a cgroup start at 0 with the container; the rows hold the increment since the previous reading.
package containermetrics

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

// The tables of the runtime database, as runtimedb.Tables registers them; HourTable is the one whose retention
// the settings change.
const (
	rawTable  = "container_metrics_raw"
	HourTable = "container_metrics_hour"
	// noticeTable holds the warnings about the limits that were sent, see limitnotice.go.
	noticeTable = "limit_notices"
)

const (
	hour = int64(time.Hour / time.Second)
	// maxCPUGap is the longest time between two readings that still gives a CPU share: after a longer gap the
	// share would be a mean over the gap, not a reading.
	maxCPUGap = 10 * time.Minute
	// maxName bounds the names, which come from the container engine.
	maxName = 200
)

// Store is the metrics of the containers in an open runtime database. It is safe for concurrent use.
type Store struct {
	rt *runtimedb.Store
	db *sql.DB
}

// New returns the store in rt.
func New(rt *runtimedb.Store) *Store { return &Store{rt: rt, db: rt.DB()} }

// Sample is one container at one moment: the names that identify it and what its cgroup shows.
type Sample struct {
	Stack, Container, Service, ID string
	Stats                         cgroup.Stats
}

func (s Sample) valid() bool {
	for _, v := range []string{s.Stack, s.Container, s.ID} {
		if v == "" || len(v) > maxName {
			return false
		}
	}
	return len(s.Service) <= maxName
}

// counters are the cumulative counters of a cgroup, in the order of the columns t_*.
type counters [7]int64

func countersOf(st cgroup.Stats) counters {
	return counters{st.CPUMicros, st.OOM, st.OOMKill, st.PidsHits, st.Periods, st.Throttled, st.ThrottledMicros}
}

// Write stores one reading of the samples at the time at, in one transaction. A sample that is invalid, or a
// time that is stored already for the container, is skipped. Refused is set when the limit of the processes
// refused one in a stored reading since the one before.
func (s *Store) Write(ctx context.Context, at time.Time, samples []Sample) (refused bool, err error) {
	if len(samples) == 0 {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, m := range samples {
		if !m.valid() {
			continue
		}
		hits, err := insertRaw(ctx, tx, at.UTC().Unix(), m)
		if err != nil {
			return false, err
		}
		refused = refused || hits > 0
	}
	return refused, tx.Commit()
}

// base is the last reading of a container before a time.
type base struct {
	ts   int64
	id   string
	cum  counters
	have bool
}

func lastReading(ctx context.Context, tx *sql.Tx, m Sample, ts int64) (b base, err error) {
	row := tx.QueryRowContext(ctx, `SELECT ts, container_id, t_cpu_usec, t_oom, t_oom_kill, t_pids_hits, t_periods, t_throttled, t_throttled_usec
		FROM `+rawTable+` WHERE stack = ? AND container = ? AND ts < ? ORDER BY ts DESC LIMIT 1`, m.Stack, m.Container, ts)
	err = row.Scan(&b.ts, &b.id, &b.cum[0], &b.cum[1], &b.cum[2], &b.cum[3], &b.cum[4], &b.cum[5], &b.cum[6])
	if err == sql.ErrNoRows {
		return base{}, nil
	}
	b.have = err == nil
	return b, err
}

// increment is what a cumulative counter gained. A counter that is smaller than before, or of another container
// ID, started again at 0, so the whole value counts. A container seen for the first time counts 0, because its
// counters may hold what happened before it was seen.
func increment(cur, prev int64, b base, sameID bool) int64 {
	switch {
	case !b.have:
		return 0
	case !sameID || cur < prev:
		return cur
	}
	return cur - prev
}

// insertRaw stores one reading and returns the processes the limit refused since the reading before, 0 when the
// reading was stored before.
func insertRaw(ctx context.Context, tx *sql.Tx, ts int64, m Sample) (int64, error) {
	b, err := lastReading(ctx, tx, m, ts)
	if err != nil {
		return 0, fmt.Errorf("read the last container metrics: %w", err)
	}
	cur := countersOf(m.Stats)
	sameID := b.have && b.id == m.ID
	var inc counters
	for i := range cur {
		inc[i] = increment(cur[i], b.cum[i], b, sameID)
	}
	var cpu any
	if dt := time.Duration(ts-b.ts) * time.Second; sameID && cur[0] >= b.cum[0] && dt > 0 && dt <= maxCPUGap {
		cpu = float64(cur[0]-b.cum[0]) / float64(dt.Microseconds()) * 100
	}
	st := m.Stats
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+rawTable+` (ts, stack, container, service, container_id, cpu_percent, memory, pids,
		memory_limit, pids_limit, cpu_limit_milli, oom, oom_kill, pids_hits, periods, throttled, throttled_usec,
		t_cpu_usec, t_oom, t_oom_kill, t_pids_hits, t_periods, t_throttled, t_throttled_usec)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ts, m.Stack, m.Container, m.Service, m.ID, cpu, st.MemoryNoCache, st.Pids, st.MemoryMax, st.PidsMax, st.CPULimitMilli,
		inc[1], inc[2], inc[3], inc[4], inc[5], inc[6], cur[0], cur[1], cur[2], cur[3], cur[4], cur[5], cur[6])
	if err != nil {
		return 0, fmt.Errorf("store container metrics: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, nil
	}
	return inc[3], nil
}

// Forget deletes everything stored for a stack, for a stack that was removed.
func (s *Store) Forget(ctx context.Context, stack string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range []string{rawTable, HourTable, noticeTable} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t+" WHERE stack = ?", stack); err != nil {
			return fmt.Errorf("forget container metrics: %w", err)
		}
	}
	return tx.Commit()
}
