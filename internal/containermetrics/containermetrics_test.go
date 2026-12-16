package containermetrics

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

var t0 = time.Date(2030, 3, 4, 10, 0, 0, 0, time.UTC)

func open(t *testing.T) (*Store, *runtimedb.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), runtimedb.File)
	rt, err := runtimedb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	return New(rt), rt, path
}

func sample(id string, st cgroup.Stats) Sample {
	return Sample{Stack: "shop", Container: "shop-web-1", Service: "web", ID: id, Stats: st}
}

func write(t *testing.T, s *Store, at time.Time, m ...Sample) {
	t.Helper()
	if _, err := s.Write(context.Background(), at, m); err != nil {
		t.Fatal(err)
	}
}

type row struct {
	cpu                                         sql.NullFloat64
	oomKill, pidsHits, periods, throttled, usec int64
}

func rows(t *testing.T, s *Store) []row {
	t.Helper()
	q, err := s.db.Query("SELECT cpu_percent, oom_kill, pids_hits, periods, throttled, throttled_usec FROM container_metrics_raw ORDER BY ts")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	var out []row
	for q.Next() {
		var r row
		if err := q.Scan(&r.cpu, &r.oomKill, &r.pidsHits, &r.periods, &r.throttled, &r.usec); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func stats(oomKill, hits, periods int64) cgroup.Stats {
	return cgroup.Stats{OOMKill: oomKill, PidsHits: hits, Periods: periods, Throttled: periods / 2, ThrottledMicros: periods * 10}
}

func TestCountersStoreTheIncrementNotTheCumulativeValue(t *testing.T) {
	s, _, _ := open(t)
	id, other := "aaaa", "bbbb"
	write(t, s, t0, sample(id, stats(5, 7, 100)))                     // seen the first time: what it counted before is not ours
	write(t, s, t0.Add(time.Minute), sample(id, stats(6, 7, 130)))    // +1 kill, +30 periods
	write(t, s, t0.Add(2*time.Minute), sample(id, stats(2, 1, 20)))   // restarted, same ID: starts at 0 again
	write(t, s, t0.Add(3*time.Minute), sample(other, stats(1, 0, 8))) // recreated: new ID, new counters
	got := rows(t, s)
	want := []row{{oomKill: 0, pidsHits: 0, periods: 0}, {oomKill: 1, pidsHits: 0, periods: 30, throttled: 15, usec: 300},
		{oomKill: 2, pidsHits: 1, periods: 20, throttled: 10, usec: 200}, {oomKill: 1, pidsHits: 0, periods: 8, throttled: 4, usec: 80}}
	for i := range want {
		got[i].cpu = sql.NullFloat64{}
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestARestartOfTheServiceDoesNotCountAnOldStateAgain(t *testing.T) {
	s, rt, _ := open(t)
	write(t, s, t0, sample("aaaa", stats(5, 7, 100)))
	write(t, s, t0.Add(time.Minute), sample("aaaa", stats(6, 7, 100)))
	// The service starts again after a gap: a new store on the same database, the container unchanged.
	s = New(rt)
	write(t, s, t0.Add(30*time.Minute), sample("aaaa", stats(6, 7, 100)))
	write(t, s, t0.Add(31*time.Minute), sample("aaaa", stats(7, 7, 100)))
	var sum int64
	for _, r := range rows(t, s) {
		sum += r.oomKill
	}
	if sum != 2 {
		t.Fatalf("kills counted = %d, want 2", sum)
	}
}

func TestCPUShareIsTheUseOverTheTimeAndEmptyWithoutAnEarlierReading(t *testing.T) {
	s, _, _ := open(t)
	write(t, s, t0, sample("aaaa", cgroup.Stats{CPUMicros: 1_000_000}))
	write(t, s, t0.Add(time.Minute), sample("aaaa", cgroup.Stats{CPUMicros: 1_000_000 + 30_000_000})) // half a core
	write(t, s, t0.Add(2*time.Minute), sample("aaaa", cgroup.Stats{CPUMicros: 10}))                   // counter restarted
	write(t, s, t0.Add(40*time.Minute), sample("aaaa", cgroup.Stats{CPUMicros: 60_000_000}))          // after a long gap
	got := rows(t, s)
	if got[0].cpu.Valid || !got[1].cpu.Valid || got[1].cpu.Float64 != 50 || got[2].cpu.Valid || got[3].cpu.Valid {
		t.Fatalf("cpu = %+v", got)
	}
}

func TestInvalidNamesAreSkippedAndANameIsNotTheID(t *testing.T) {
	s, _, _ := open(t)
	long := make([]byte, maxName+1)
	for i := range long {
		long[i] = 'x'
	}
	write(t, s, t0, Sample{Stack: string(long), Container: "c", ID: "a"}, Sample{Stack: "s", Container: "", ID: "a"}, sample("aaaa", cgroup.Stats{}))
	if n := len(rows(t, s)); n != 1 {
		t.Fatalf("rows = %d", n)
	}
}

// minutes writes one reading per minute from the start of the hour with memory 1..n and pids 10.
func minutes(t *testing.T, s *Store, hour time.Time, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		write(t, s, hour.Add(time.Duration(i)*time.Minute), sample("aaaa", cgroup.Stats{MemoryNoCache: int64(i + 1), Pids: 10, MemoryMax: 1000,
			PidsMax: 50, CPULimitMilli: 500, CPUMicros: int64(i) * 6_000_000, OOMKill: int64(i / 10)}))
	}
}

func TestHourHoldsMinMeanMaxAndNearestRankP95(t *testing.T) {
	s, _, _ := open(t)
	minutes(t, s, t0, 60)
	if err := s.Compact(context.Background(), t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var h [13]float64
	err := s.db.QueryRow(`SELECT samples, cpu_samples, memory_min, memory_max, memory_p95, memory_avg, pids_max, memory_limit, oom_kill,
		cpu_min, cpu_avg, cpu_max, cpu_p95 FROM container_metrics_hour`).Scan(&h[0], &h[1], &h[2], &h[3], &h[4], &h[5], &h[6], &h[7], &h[8],
		&h[9], &h[10], &h[11], &h[12])
	if err != nil {
		t.Fatal(err)
	}
	// 60 values 1..60: the 95th percentile by nearest rank is the 57th value. The CPU share is 10% every minute but
	// the first, which has no earlier reading.
	if want := [13]float64{60, 59, 1, 60, 57, 30.5, 10, 1000, 5, 10, 10, 10, 10}; h != want {
		t.Fatalf("hour = %v, want %v", h, want)
	}
}

func TestCompactIsRepeatableCatchesUpAndIgnoresAClockThatStepsBack(t *testing.T) {
	s, _, _ := open(t)
	minutes(t, s, t0, 3)
	minutes(t, s, t0.Add(time.Hour), 3)
	minutes(t, s, t0.Add(5*time.Hour), 3) // after a pause of hours
	ctx := context.Background()
	if err := s.Compact(ctx, t0.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		if err := s.db.QueryRow("SELECT count(*) FROM container_metrics_hour").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 3 {
		t.Fatalf("hours = %d", count())
	}
	// A reading that lands in a closed hour (the clock stepped back) never changes the hour.
	write(t, s, t0.Add(10*time.Minute), sample("aaaa", cgroup.Stats{MemoryNoCache: 9999}))
	for _, now := range []time.Time{t0.Add(6 * time.Hour), t0.Add(30 * time.Minute)} {
		if err := s.Compact(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	var max int64
	if err := s.db.QueryRow("SELECT memory_max FROM container_metrics_hour WHERE hour = ?", t0.Unix()).Scan(&max); err != nil || count() != 3 || max != 3 {
		t.Fatalf("hours = %d, max = %d, %v", count(), max, err)
	}
	// The hour that is not over stays raw.
	write(t, s, t0.Add(7*time.Hour), sample("aaaa", cgroup.Stats{}))
	if err := s.Compact(ctx, t0.Add(7*time.Hour+time.Minute)); err != nil || count() != 3 {
		t.Fatalf("hours = %d, %v", count(), err)
	}
}

func TestReadJoinsHoursAndMinutesWithoutCountingAnyTwice(t *testing.T) {
	s, _, _ := open(t)
	minutes(t, s, t0, 60)                // memory 1..60, becomes an hour
	minutes(t, s, t0.Add(time.Hour), 10) // memory 1..10, stays raw
	if err := s.Compact(context.Background(), t0.Add(time.Hour+30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// A limit that changed in the raw part wins as the newest.
	write(t, s, t0.Add(time.Hour+20*time.Minute), sample("aaaa", cgroup.Stats{MemoryNoCache: 100, MemoryMax: 2000, OOMKill: 20}))
	got, err := s.Read(context.Background(), "shop", t0, t0.Add(3*time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("read = %+v, %v", got, err)
	}
	g := got[0]
	wantAvg := (30.5*60 + 5.5*10 + 100) / 71
	want := Summary{Stack: "shop", Container: "shop-web-1", Service: "web", Samples: 71, MemoryLimit: 2000, PidsLimit: 0,
		Memory: Stat{Min: 1, Avg: g.Memory.Avg, Max: 100, P95: 58, Count: 71}, Pids: Stat{Min: 0, Avg: g.Pids.Avg, Max: 10, P95: 10, Count: 71},
		CPU: g.CPU, Counters: g.Counters, Oldest: t0}
	if g != want || g.Memory.Avg-wantAvg > 1e-9 || wantAvg-g.Memory.Avg > 1e-9 {
		t.Fatalf("summary = %+v, want %+v (avg %v)", g, want, wantAvg)
	}
	if got[0].Counters.OOMKill < 5 {
		t.Fatalf("summary = %+v", got[0])
	}
	if other, err := s.Read(context.Background(), "other", t0, t0.Add(3*time.Hour)); err != nil || len(other) != 0 {
		t.Fatalf("other = %+v, %v", other, err)
	}
	if all, err := s.Read(context.Background(), "", t0, t0.Add(3*time.Hour)); err != nil || len(all) != 1 {
		t.Fatalf("all = %+v, %v", all, err)
	}
}

func TestRetentionKeepsRawFor48HoursAndHoursAsSet(t *testing.T) {
	s, rt, _ := open(t)
	minutes(t, s, t0, 60)
	ctx := context.Background()
	if err := s.Compact(ctx, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	count := func(table string) (n int) {
		if err := s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := rt.Prune(ctx, t0.Add(47*time.Hour)); err != nil || count("container_metrics_raw") != 60 {
		t.Fatalf("raw = %d, %v", count("container_metrics_raw"), err)
	}
	if err := rt.Prune(ctx, t0.Add(50*time.Hour)); err != nil || count("container_metrics_raw") != 0 || count(HourTable) != 1 {
		t.Fatalf("raw = %d, hours = %d, %v", count("container_metrics_raw"), count(HourTable), err)
	}
	if err := rt.SetKeep(HourTable, MinKeep); err != nil {
		t.Fatal(err)
	}
	if err := rt.Prune(ctx, t0.Add(8*24*time.Hour)); err != nil || count(HourTable) != 0 {
		t.Fatalf("hours = %d, %v", count(HourTable), err)
	}
}

func TestForgetDeletesOneStackOnly(t *testing.T) {
	s, _, _ := open(t)
	write(t, s, t0, sample("aaaa", cgroup.Stats{}), Sample{Stack: "blog", Container: "blog-db-1", ID: "cccc"})
	minutes(t, s, t0.Add(time.Hour), 2)
	if err := s.Compact(context.Background(), t0.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.Forget(context.Background(), "shop"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Read(context.Background(), "", t0, t0.Add(4*time.Hour))
	if err != nil || len(got) != 1 || got[0].Stack != "blog" {
		t.Fatalf("left = %+v, %v", got, err)
	}
}

// Once the readings of an hour are gone, its stored row stands in with its own percentile.
func TestReadUsesTheHourOnceItsReadingsAreGone(t *testing.T) {
	s, _, _ := open(t)
	minutes(t, s, t0, 60)
	minutes(t, s, t0.Add(time.Hour), 10)
	if err := s.Compact(context.Background(), t0.Add(time.Hour+30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM "+rawTable+" WHERE ts < ?", t0.Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	got, err := s.Read(context.Background(), "shop", t0, t0.Add(3*time.Hour))
	if err != nil || len(got) != 1 || got[0].Samples != 70 || got[0].Memory.P95 != 57 || got[0].Memory.Max != 60 {
		t.Fatalf("read = %+v, %v", got, err)
	}
}
