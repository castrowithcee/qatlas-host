package service_test

import (
	"context"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

const week = 7 * 24 * 3600

// seedMetrics writes the readings of three minutes of two containers of the stack plain-stack through a second
// handle of the database: web with a memory limit and a CPU limit of half a core, whose peak comes in the first
// minute, and a gone one without limits whose peak comes in the second.
func seedMetrics(t *testing.T, h *harness) {
	t.Helper()
	db, err := runtimedb.Open(runtimedb.Path(h.state))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s := containermetrics.New(db)
	start := time.Now().Add(-2 * time.Hour).Truncate(time.Minute)
	for i, mem := range [][2]int64{{600, 100}, {100, 500}, {100, 100}} {
		web := cgroup.Stats{MemoryNoCache: mem[0], Pids: 5, MemoryMax: 1000, PidsMax: 10, CPULimitMilli: 500, OOM: int64(i), OOMKill: int64(i / 2),
			CPUMicros: int64(i) * 12_000_000, Periods: int64(i * 100), Throttled: int64(i * 25)}
		old := cgroup.Stats{MemoryNoCache: mem[1], Pids: 1, CPUMicros: int64(i) * 6_000_000}
		_, err := s.Write(context.Background(), start.Add(time.Duration(i)*time.Minute), []containermetrics.Sample{
			{Stack: "plain-stack", Container: "plain-stack-web-1", Service: "web", ID: "a", Stats: web},
			{Stack: "plain-stack", Container: "plain-stack-old-1", Service: "old", ID: "b", Stats: old}})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestContainerStatsSumsTheContainersAtTheSameTimeAndKeepsGoneOnes(t *testing.T) {
	h := bound(t, &fakeDeployer{})
	seedMetrics(t, h)
	var res control.ContainerStatsResult
	if err := h.call(control.ContainerStatsCommand, control.ContainerStatsArgs{Stack: "plain-stack", Seconds: week}, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Containers) != 2 || res.Total == nil || res.Oldest == nil || res.UpperBound {
		t.Fatalf("res = %+v", res)
	}
	checkGone(t, res.Containers[0])
	checkWeb(t, res.Containers[1])
	// The peaks 600 and 500 come at different times: the sums are 700, 600 and 200.
	if res.Total.Memory.Peak != 700 || res.Total.Memory.P95 != 700 || res.Total.Pids.Peak != 6 {
		t.Fatalf("total = %+v", res.Total)
	}
}

func checkWeb(t *testing.T, web control.ContainerStats) {
	t.Helper()
	if web.Name != "plain-stack-web-1" || web.Service != "web" || web.Samples != 3 {
		t.Fatalf("web = %+v", web)
	}
	// 600 of 1000 bytes; the CPU limit of 500 thousandths is 50 percent of a core, the process limit is 10.
	got := []float64{web.Memory.Peak, *web.Memory.Limit, *web.Memory.Utilization, *web.CPU.Limit, *web.Pids.Limit, *web.Pids.Utilization,
		float64(web.OOM), float64(web.OOMKills), *web.ThrottledPercent}
	if want := []float64{600, 1000, 60, 50, 10, 50, 2, 1, 25}; !slices.Equal(got, want) {
		t.Fatalf("web = %v, want %v", got, want)
	}
}

func checkGone(t *testing.T, old control.ContainerStats) {
	t.Helper()
	if old.Name != "plain-stack-old-1" || old.Memory.Peak != 500 || old.Memory.Limit != nil || old.Memory.Utilization != nil ||
		old.CPU.Limit != nil || old.ThrottledPercent != nil {
		t.Fatalf("old = %+v", old)
	}
}

func TestContainerStatsRefusals(t *testing.T) {
	h := bound(t, &fakeDeployer{})
	var res control.ContainerStatsResult
	if err := h.call(control.ContainerStatsCommand, control.ContainerStatsArgs{Stack: "plain-stack", Seconds: week}, &res); err != nil || res.Containers == nil || len(res.Containers) != 0 || res.Total != nil {
		t.Fatalf("without data: %+v, %v", res, err)
	}
	for _, a := range []control.ContainerStatsArgs{{Stack: "../x", Seconds: week}, {Stack: "plain-stack", Seconds: 3599}, {Stack: "plain-stack", Seconds: control.ContainerStatsMaxSeconds + 1}} {
		wantCode(t, h.call(control.ContainerStatsCommand, a, nil), control.CodeInvalid)
	}
	wantCode(t, h.call(control.ContainerStatsCommand, control.ContainerStatsArgs{Stack: "no-such-stack", Seconds: week}, nil), control.CodeNoSuchStack)
}

func TestContainerStatsNamesAnUnusableRuntimeDatabase(t *testing.T) {
	h := newHarness(t)
	if err := os.MkdirAll(h.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runtimedb.Path(h.state), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	h.run(nil, withPeers(t, &peers{}, &atomic.Pointer[control.Registry]{}))
	wantCode(t, h.call(control.ContainerStatsCommand, control.ContainerStatsArgs{Stack: "plain-stack", Seconds: week}, nil), control.CodeNoMetrics)
}
