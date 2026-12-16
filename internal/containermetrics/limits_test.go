package containermetrics

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
)

var tn = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

const gib = 1024 * mib

// mem builds one reading per minute with the given memory values (in MiB) against a limit of 1000 MiB, ending at
// the minute 0 of tn; mem[len-1] is the newest.
func mem(values ...int64) []minute {
	var out []minute
	for i, v := range values {
		out = append(out, minute{ts: tn.Add(-time.Duration(len(values)-1-i) * time.Minute).Unix(), memory: v * mib, memoryLimit: 1000 * mib})
	}
	return out
}

func repeat(v int64, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func nearOf(t *testing.T, rows []minute, res Resource) (Near, bool) {
	t.Helper()
	c := assess(rows, Summary{Stack: "s", Container: "c"}, tn)
	for _, n := range c.Near {
		if n.Resource == res {
			return n, true
		}
	}
	return Near{}, false
}

func TestNearLimitNeedsTenMinutesAtEightyPercent(t *testing.T) {
	for _, c := range []struct {
		name   string
		values []int64
		near   bool
	}{
		{"80% over 10 minutes", repeat(800, 11), true},
		{"80% over 9 minutes", repeat(800, 10), false},
		{"79% over 20 minutes", repeat(799, 21), false},
		{"a dip ends the stretch", append(append(repeat(900, 6), 100), repeat(900, 6)...), false},
	} {
		if _, ok := nearOf(t, mem(c.values...), Memory); ok != c.near {
			t.Errorf("%s: near = %v", c.name, ok)
		}
	}
}

func TestAGapEndsTheStretch(t *testing.T) {
	rows := mem(repeat(900, 12)...)
	// Move the first six readings 4 minutes back: a gap of more than 3 minutes splits the stretch into 5 and 5 minutes.
	for i := 0; i < 6; i++ {
		rows[i].ts -= 4 * 60
	}
	if _, ok := nearOf(t, rows, Memory); ok {
		t.Error("near across a gap of 5 minutes")
	}
	// A gap of exactly 3 minutes is none.
	rows = mem(repeat(900, 12)...)
	for i := 0; i < 6; i++ {
		rows[i].ts -= 2 * 60
	}
	if n, ok := nearOf(t, rows, Memory); !ok || n.Peak != 900*mib || n.Percent != 90 {
		t.Errorf("near = %+v, %v", n, ok)
	}
}

func TestProcessRefusalIsImmediateUnderTheCurrentLimitOnly(t *testing.T) {
	rows := []minute{{ts: tn.Add(-2 * time.Minute).Unix(), pids: 10, pidsLimit: 100, hits: 3}, {ts: tn.Unix(), pids: 10, pidsLimit: 100}}
	n, ok := nearOf(t, rows, Processes)
	if !ok || !n.Immediate || n.Hits != 3 || n.Last != tn.Add(-2*time.Minute) {
		t.Fatalf("near = %+v, %v", n, ok)
	}
	// The refusal happened under a limit that is not set any more, so it does not count.
	rows[0].pidsLimit = 20
	if _, ok := nearOf(t, rows, Processes); ok {
		t.Error("refusal under another limit counts")
	}
}

func TestRaisedOrRemovedLimitEndsTheFinding(t *testing.T) {
	rows := mem(repeat(900, 30)...)
	if _, ok := nearOf(t, rows, Memory); !ok {
		t.Fatal("not near")
	}
	rows[len(rows)-1].memoryLimit = 2000 * mib // 900 of 2000 is 45 %
	if _, ok := nearOf(t, rows, Memory); ok {
		t.Error("still near after the limit was raised")
	}
	rows[len(rows)-1].memoryLimit = 0
	c := assess(rows, Summary{}, tn)
	if len(c.Near) != 0 || len(c.Missing) != 2 || c.Missing[0].Resource != Memory || c.Missing[1].Resource != Processes {
		t.Errorf("assessment = %+v", c)
	}
}

func TestMissingLimitIsOnlyMemoryAndProcesses(t *testing.T) {
	c := assess([]minute{{ts: tn.Unix(), pidsLimit: 50}}, Summary{}, tn)
	if len(c.Missing) != 1 || c.Missing[0].Resource != Memory || len(c.Near) != 0 {
		t.Errorf("assessment = %+v", c)
	}
}

func TestContainerThatDoesNotRunHasNothingToSay(t *testing.T) {
	rows := mem(repeat(900, 30)...)
	if c := assess(rows, Summary{}, tn.Add(10*time.Minute)); len(c.Near) != 1 {
		t.Errorf("10 minutes old: %+v", c)
	}
	if c := assess(rows, Summary{}, tn.Add(10*time.Minute+time.Second)); len(c.Near)+len(c.Missing) != 0 {
		t.Errorf("older than 10 minutes: %+v", c)
	}
}

func TestCPUNearLimitSkipsTheMissingFirstShare(t *testing.T) {
	var rows []minute
	for i := 0; i < 12; i++ {
		m := minute{ts: tn.Add(-time.Duration(11-i) * time.Minute).Unix(), memoryLimit: gib, pidsLimit: 100, cpuMilli: 500, cpu: sql.NullFloat64{Float64: 45, Valid: i > 0}}
		rows = append(rows, m)
	}
	n, ok := nearOf(t, rows, CPU)
	if !ok || n.Limit != 50 || n.Percent != 90 {
		t.Fatalf("near = %+v, %v", n, ok)
	}
}

func TestSuggestion(t *testing.T) {
	old := tn.Add(-48 * time.Hour)
	for _, c := range []struct {
		name  string
		res   Resource
		sum   Summary
		limit float64
		want  float64
	}{
		{"memory 1.5 times, rounded", Memory, Summary{Memory: Stat{Max: 400 * mib}, Oldest: old}, 0, 640 * mib},
		{"memory at the limit twice", Memory, Summary{Memory: Stat{Max: 400 * mib}, Oldest: old}, 410 * mib, 832 * mib},
		{"memory after a kill twice", Memory, Summary{Memory: Stat{Max: 400 * mib}, Counters: Counters{OOM: 1}, Oldest: old}, 500 * mib, 832 * mib},
		{"memory above one GiB", Memory, Summary{Memory: Stat{Max: 1000 * mib}, Oldest: old}, 0, 1536 * mib},
		{"processes 3 times", Processes, Summary{Pids: Stat{Max: 40}, Oldest: old}, 0, 150},
		{"processes after a refusal 4 times", Processes, Summary{Pids: Stat{Max: 40}, Counters: Counters{PidsHits: 1}, Oldest: old}, 100, 200},
		{"processes above 500 in hundreds", Processes, Summary{Pids: Stat{Max: 200}, Oldest: old}, 0, 600},
		{"cpu 1.5 times in quarters", CPU, Summary{CPU: Stat{Max: 90}, Oldest: old}, 0, 150},
		{"cpu throttled in 10% of the periods", CPU, Summary{CPU: Stat{Max: 40}, Counters: Counters{Periods: 100, Throttled: 10}, Oldest: old}, 50, 100},
		{"cpu throttled in 9% of the periods", CPU, Summary{CPU: Stat{Max: 40}, Counters: Counters{Periods: 100, Throttled: 9}, Oldest: old}, 50, 75},
		{"never at or below the limit", Memory, Summary{Memory: Stat{Max: 10 * mib}, Oldest: old}, 640 * mib, 704 * mib},
	} {
		if got := suggest(c.res, c.sum, c.limit, tn); got.Value != c.want || got.Preliminary {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSuggestionIsPreliminaryWithLessThanADayOfHistory(t *testing.T) {
	if !suggest(Memory, Summary{Oldest: tn.Add(-23 * time.Hour)}, 0, tn).Preliminary {
		t.Error("23 hours is not preliminary")
	}
	if suggest(Memory, Summary{Oldest: tn.Add(-24 * time.Hour)}, 0, tn).Preliminary {
		t.Error("24 hours is preliminary")
	}
	if !suggest(Memory, Summary{}, 0, tn).Preliminary {
		t.Error("no history is not preliminary")
	}
}

func TestTexts(t *testing.T) {
	for _, c := range []struct {
		s    Suggestion
		want string
	}{
		{Suggestion{Memory, 768 * mib, false}, "mem_limit: 768m"},
		{Suggestion{Memory, 2 * gib, false}, "mem_limit: 2g"},
		{Suggestion{Processes, 150, false}, "pids_limit: 150"},
		{Suggestion{CPU, 125, false}, "cpus: 1.25"},
	} {
		if got := c.s.Compose(); got != c.want {
			t.Errorf("%v: %q", c.s, got)
		}
	}
	if got := Format(Memory, 1.5*gib); got != "1.5 GiB" {
		t.Errorf("format %q", got)
	}
	n := Near{Resource: Processes, Peak: 90, Limit: 100, Percent: 90, Hits: 2, Last: tn}
	if got := n.Detail(); got != "processes reached 90 of its limit of 100 (90%), last at 2030-03-04 12:00 UTC; the limit refused 2 new processes" {
		t.Errorf("detail %q", got)
	}
	if got := (Suggestion{Memory, gib, true}).Text(); got != "set mem_limit: 1g in the compose file (preliminary: the history is shorter than 24 hours)" {
		t.Errorf("text %q", got)
	}
}

// The store path: the newest value decides the limit, a stopped container and a container without a finding are not listed.
func TestStoreLimits(t *testing.T) {
	s, _, _ := open(t)
	ctx := context.Background()
	at := func(i int) time.Time { return tn.Add(-time.Duration(i) * time.Minute) }
	for i := 12; i >= 0; i-- {
		write(t, s, at(i),
			sample("a", cgroup.Stats{MemoryNoCache: 900 * mib, MemoryMax: 1000 * mib, Pids: 10, PidsMax: 100}),
			Sample{Stack: "shop", Container: "shop-idle-1", Service: "idle", ID: "b", Stats: cgroup.Stats{MemoryNoCache: 10 * mib, MemoryMax: gib, Pids: 1, PidsMax: 100}})
	}
	write(t, s, at(30), Sample{Stack: "shop", Container: "shop-gone-1", ID: "c", Stats: cgroup.Stats{MemoryNoCache: 900 * mib}})
	got, err := s.Limits(ctx, tn)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Container != "shop-web-1" || len(got[0].Near) != 1 || got[0].Near[0].Resource != Memory ||
		got[0].Near[0].Percent != 90 || !got[0].Near[0].Suggestion.Preliminary || len(got[0].Missing) != 0 {
		t.Fatalf("limits = %+v", got)
	}
}
