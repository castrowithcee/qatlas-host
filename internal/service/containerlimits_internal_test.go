package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

var limitsNow = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

// seedLimits writes 15 minutes of two containers of the stack shop: web uses 90 % of a memory limit of 1000 MiB and has
// no process limit, db has all limits and uses little.
func seedLimits(t *testing.T) *limitsService {
	t.Helper()
	rt, err := runtimedb.Open(filepath.Join(t.TempDir(), runtimedb.File))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	s := containermetrics.New(rt)
	const mib = 1 << 20
	for i := 14; i >= 0; i-- {
		_, err := s.Write(context.Background(), limitsNow.Add(-time.Duration(i)*time.Minute), []containermetrics.Sample{
			{Stack: "shop", Container: "shop-web-1", Service: "web", ID: "a", Stats: cgroup.Stats{MemoryNoCache: 900 * mib, MemoryMax: 1000 * mib, Pids: 20}},
			{Stack: "shop", Container: "shop-db-1", Service: "db", ID: "b", Stats: cgroup.Stats{MemoryNoCache: 10 * mib, MemoryMax: 1000 * mib, Pids: 2, PidsMax: 100}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	return &limitsService{store: s, now: func() time.Time { return limitsNow }}
}

func TestContainerLimitsAnswersNearAndMissing(t *testing.T) {
	res, err := seedLimits(t).read(context.Background())
	if err != nil || len(res.Containers) != 1 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	web := res.Containers[0]
	if web.Name != "shop-web-1" || len(web.Near) != 1 || web.Near[0].Resource != "memory" || web.Near[0].Percent != 90 ||
		web.Near[0].Suggestion.Compose != "mem_limit: 1408m" || !web.Near[0].Suggestion.Preliminary ||
		len(web.Missing) != 1 || web.Missing[0].Resource != "processes" || web.Missing[0].Compose != "pids_limit: 100" {
		t.Fatalf("web = %+v", web)
	}
}

func TestContainerLimitsWithoutADatabaseSaysSo(t *testing.T) {
	_, err := (&limitsService{}).read(context.Background())
	if ce, ok := err.(*control.Error); !ok || ce.Code != control.CodeNoMetrics {
		t.Fatalf("err = %v", err)
	}
}

// A stack check names the container near a limit as a warning and the one without a limit as a hint, and both with a fix.
func TestStackCheckHintsFromTheLimits(t *testing.T) {
	r := &repoService{limits: seedLimits(t)}
	got := r.limitHints(context.Background())["shop"]
	if len(got.Near) != 1 || !strings.HasPrefix(got.Near[0].Cause, "container shop-web-1: memory reached 900 MiB of its limit of 1000 MiB (90%)") ||
		!strings.Contains(got.Near[0].Fix, "set mem_limit: 1408m in the compose file") {
		t.Errorf("near = %+v", got.Near)
	}
	if len(got.Missing) != 1 || !strings.Contains(got.Missing[0].Cause, "has no limit for processes") || !strings.Contains(got.Missing[0].Fix, "pids_limit: 100") {
		t.Errorf("missing = %+v", got.Missing)
	}
	if (&repoService{}).limitHints(context.Background()) != nil {
		t.Error("hints without a history")
	}
}
