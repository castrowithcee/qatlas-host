package service

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func TestDuringWork(t *testing.T) {
	now := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	ended := func(ago time.Duration) *engine.RunRecord {
		return &engine.RunRecord{ID: "r-" + ago.String(), Started: now.Add(-ago - time.Minute), Duration: time.Minute}
	}
	snap := func(active, runs map[string]string, last map[string]*engine.RunRecord) engine.Snapshot {
		st := map[string]engine.StackState{}
		for n, r := range last {
			st[n] = engine.StackState{LastRun: r}
		}
		return engine.Snapshot{State: engine.State{Stacks: st}, Active: active, Runs: runs}
	}
	const window = 30 * time.Second
	cases := map[string]struct {
		snap engine.Snapshot
		want During
	}{
		"running run": {snap(map[string]string{"proxy": "r1"}, map[string]string{"proxy": "r1"}, nil), During{Stack: "proxy", Run: "r1"}},
		"action":      {snap(map[string]string{"proxy": "container restart"}, nil, nil), During{Stack: "proxy", Action: "container restart"}},
		"own run":     {snap(map[string]string{"web": "r1"}, map[string]string{"web": "r1"}, nil), During{}},
		"ended 20 s ago": {snap(nil, nil, map[string]*engine.RunRecord{"proxy": ended(20 * time.Second)}),
			During{Stack: "proxy", Run: "r-20s"}},
		"ended 2 min ago": {snap(nil, nil, map[string]*engine.RunRecord{"proxy": ended(2 * time.Minute)}), During{}},
		"own run ended":   {snap(nil, nil, map[string]*engine.RunRecord{"web": ended(5 * time.Second)}), During{}},
	}
	for name, c := range cases {
		if got := duringWork(c.snap, "web", now, window); got != c.want {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

func TestMonitorEventsNameAnotherStacksRun(t *testing.T) {
	r := newReadyRig(t)
	r.green.Store(true)
	r.poll(30 * time.Second)
	r.green.Store(false)
	// The run ends 20 s before the reading that finds the loss of readiness.
	r.eng.states["db"] = engine.StackState{LastRun: &engine.RunRecord{ID: "db-run",
		Started: r.clock.now.Add(10 * time.Second), Duration: 20 * time.Second}}
	r.poll(30 * time.Second)
	if len(r.events) != 1 || r.events[0].During != (During{Stack: "db", Run: "db-run"}) {
		t.Fatalf("events %+v", r.events)
	}
}
