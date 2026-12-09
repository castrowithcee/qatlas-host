package resourcealert

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

var t0 = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

func at(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

// testSettings has a 5 minute hold on every rule.
func testSettings() Settings {
	s := DefaultSettings()
	s.Disk.DurationSeconds, s.Inodes.DurationSeconds, s.Memory.DurationSeconds, s.Load.DurationSeconds = 300, 300, 300, 300
	return s
}

func newEval(t *testing.T) *Evaluator {
	t.Helper()
	e, err := New(testSettings())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func fsUsage(mount string, usedPct int) usage.Usage {
	return usage.Usage{Filesystems: []usage.Filesystem{{Mount: mount, TotalBytes: 100, UsedBytes: uint64(usedPct), FreeBytes: uint64(100 - usedPct)}}}
}

// run feeds one value per minute starting at minute from and returns the transitions with their minute.
func run(e *Evaluator, from int, vals []int, mk func(int) usage.Usage) map[int]Transition {
	out := map[int]Transition{}
	for i, v := range vals {
		for _, tr := range e.Evaluate(at(from+i), mk(v)) {
			out[from+i] = tr
		}
	}
	return out
}

func disk(v int) usage.Usage { return fsUsage("/data", v) }

func rep(v, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func TestShortExceedanceDoesNotReport(t *testing.T) {
	e := newEval(t)
	if got := run(e, 0, append(append(rep(50, 3), rep(90, 5)...), rep(50, 5)...), disk); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestWarningAfterDuration(t *testing.T) {
	e := newEval(t)
	got := run(e, 0, append(rep(50, 3), rep(90, 10)...), disk)
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	tr := got[8] // first 90 at minute 3, held 5 minutes
	want := Transition{Subject: Subject{KindDisk, "/data"}, From: LevelOK, To: LevelWarning, Value: 90, Threshold: 85, Time: at(8)}
	if tr != want {
		t.Fatalf("got %+v, want %+v", tr, want)
	}
	if a := e.Active(); len(a) != 1 || a[0].Level != LevelWarning || a[0].Since != at(8) || a[0].Value != 90 {
		t.Fatalf("active %+v", a)
	}
}

func TestEscalateAndDeescalate(t *testing.T) {
	e := newEval(t)
	vals := append(append(append(rep(90, 6), rep(97, 7)...), rep(90, 7)...), rep(50, 7)...)
	got := run(e, 0, vals, disk)
	steps := []struct {
		min      int
		from, to Level
		thr      float64
	}{
		{5, LevelOK, LevelWarning, 85},
		{11, LevelWarning, LevelCritical, 95},
		{18, LevelCritical, LevelWarning, 95}, // below 95 since minute 13
		{25, LevelWarning, LevelOK, 85},       // below 85 since minute 20
	}
	if len(got) != len(steps) {
		t.Fatalf("got %v", got)
	}
	for _, s := range steps {
		if tr, ok := got[s.min]; !ok || tr.From != s.from || tr.To != s.to || tr.Threshold != s.thr {
			t.Fatalf("minute %d: %+v", s.min, got[s.min])
		}
	}
	if len(e.Active()) != 0 {
		t.Fatal("still active")
	}
}

func TestNoFlapAtThreshold(t *testing.T) {
	e := newEval(t)
	run(e, 0, rep(90, 6), disk) // warning from minute 5
	var vals []int
	for i := 0; i < 20; i++ { // alternating around 85: never 5 minutes below
		vals = append(vals, 84, 85, 84, 86)
	}
	if got := run(e, 6, vals, disk); len(got) != 0 {
		t.Fatalf("flapped: %v", got)
	}
}

func TestZeroDurationReportsAtOnce(t *testing.T) {
	s := testSettings()
	s.Disk.DurationSeconds = 0
	e, _ := New(s)
	if got := e.Evaluate(at(0), disk(96)); len(got) != 1 || got[0].To != LevelCritical {
		t.Fatalf("got %v", got)
	}
}

func TestVanishedFilesystemResolves(t *testing.T) {
	e := newEval(t)
	run(e, 0, rep(97, 6), disk)
	got := e.Evaluate(at(6), usage.Usage{})
	if len(got) != 1 || got[0].To != LevelOK || !got[0].Gone || got[0].From != LevelCritical || got[0].Value != 97 || got[0].Threshold != 95 {
		t.Fatalf("got %+v", got)
	}
	if len(e.Active()) != 0 || len(e.Evaluate(at(7), usage.Usage{})) != 0 {
		t.Fatal("state kept")
	}
}

func TestMissingValuesChangeNothing(t *testing.T) {
	e := newEval(t)
	mem := func(v int) usage.Usage {
		return usage.Usage{Memory: &usage.Memory{TotalBytes: 100, UsedBytes: uint64(v)}}
	}
	run(e, 0, rep(96, 6), mem)
	if a := e.Active(); len(a) != 1 || a[0].Kind != KindMemory || a[0].Level != LevelCritical {
		t.Fatalf("active %+v", a)
	}
	for _, u := range []usage.Usage{{}, {Memory: &usage.Memory{}}, {Load: &usage.Load{One: 0}, Cores: 0}} {
		if got := e.Evaluate(at(30), u); len(got) != 0 {
			t.Fatalf("got %v", got)
		}
	}
	if len(e.Active()) != 1 {
		t.Fatal("level lost")
	}
}

func TestMemoryIncludesSwap(t *testing.T) {
	u := usage.Usage{Memory: &usage.Memory{TotalBytes: 100, UsedBytes: 100}, Swap: &usage.Memory{TotalBytes: 100, UsedBytes: 0}}
	if r := readings(u); len(r) != 1 || r[0].Value != 50 {
		t.Fatalf("got %v", r)
	}
	u.Swap = nil
	if r := readings(u); r[0].Value != 100 {
		t.Fatalf("got %v", r)
	}
}

func TestLoadRelativeToCores(t *testing.T) {
	e := newEval(t)
	load := func(v int) usage.Usage { return usage.Usage{Cores: 4, Load: &usage.Load{One: float64(v) / 10}} }
	got := run(e, 0, rep(70, 6), load) // 7.0 on 4 cores is 1.75
	if tr := got[5]; tr.To != LevelWarning || tr.Value != 1.75 || tr.Threshold != 1.5 {
		t.Fatalf("got %+v", got)
	}
}

func TestInodesWithoutCountAreSkipped(t *testing.T) {
	e := newEval(t)
	u := usage.Usage{Filesystems: []usage.Filesystem{{Mount: "/b", TotalBytes: 100, InodesFree: 0}}}
	if r := readings(u); len(r) != 1 || r[0].Subject.Kind != KindDisk {
		t.Fatalf("got %v", r)
	}
	u.Filesystems[0].InodesTotal, u.Filesystems[0].InodesUsed = 100, 96
	got := run(e, 0, rep(0, 6), func(int) usage.Usage { return u })
	if tr := got[5]; tr.Kind != KindInodes || tr.To != LevelCritical || tr.Value != 96 {
		t.Fatalf("got %+v", got)
	}
	// the file system reports no count any more: the inode level ends
	u.Filesystems[0].InodesTotal = 0
	if got := e.Evaluate(at(10), u); len(got) != 1 || got[0].Kind != KindInodes || !got[0].Gone {
		t.Fatalf("got %+v", got)
	}
}

func TestSnapshotRestore(t *testing.T) {
	e := newEval(t)
	run(e, 0, rep(97, 6), disk)
	b, err := json.Marshal(e.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var snap Snapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		t.Fatal(err)
	}
	e2 := newEval(t)
	if err := e2.Restore(snap); err != nil {
		t.Fatal(err)
	}
	// the level is not reported again, the hold time counts anew: ending takes 5 minutes below
	got := run(e2, 100, append(rep(97, 3), rep(50, 7)...), disk)
	if len(got) != 1 || got[108].From != LevelCritical || got[108].To != LevelOK { // below since minute 103
		t.Fatalf("got %v", got)
	}
	if a := e2.Active(); len(a) != 0 {
		t.Fatalf("active %+v", a)
	}
	for _, bad := range []Snapshot{{Version: 9}, {Version: 1, States: []State{{Level: "bogus"}}}} {
		if e2.Restore(bad) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestRestoredVanishedFilesystemResolves(t *testing.T) {
	e := newEval(t)
	run(e, 0, rep(97, 6), disk)
	snap := e.Snapshot()
	e2 := newEval(t)
	_ = e2.Restore(snap)
	if got := e2.Evaluate(at(50), fsUsage("/other", 10)); len(got) != 1 || !got[0].Gone {
		t.Fatalf("got %v", got)
	}
}

func TestSetSettingsAtRuntime(t *testing.T) {
	e := newEval(t)
	run(e, 0, rep(70, 6), disk)
	s := testSettings()
	s.Disk.Warning = 60
	if err := e.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	got := run(e, 6, rep(70, 6), disk)
	if len(got) != 1 || got[11].To != LevelWarning || got[11].Threshold != 60 {
		t.Fatalf("got %v", got)
	}
	s.Disk.Warning = 99
	if e.SetSettings(s) == nil {
		t.Fatal("accepted invalid")
	}
	if e.s.Disk.Warning != 60 {
		t.Fatal("invalid settings applied")
	}
}
