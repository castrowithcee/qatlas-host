package service

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

// withHistory gives the monitor of the rig a history and returns its database.
func (r *monRig) withHistory() *runtimedb.Store {
	r.t.Helper()
	rt, err := runtimedb.Open(filepath.Join(r.t.TempDir(), runtimedb.File))
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = rt.Close() })
	r.mon.History = failurehistory.New(rt)
	return rt
}

// wantRows checks the rows of a table of the history as "<container> <minutes after the start>".
func (r *monRig) wantRows(rt *runtimedb.Store, table string, start time.Time, want ...string) {
	r.t.Helper()
	rs, err := rt.DB().Query("SELECT container, ts FROM " + table + " ORDER BY ts, container")
	if err != nil {
		r.t.Fatal(err)
	}
	defer rs.Close()
	var got []string
	for rs.Next() {
		var c string
		var ts int64
		if err := rs.Scan(&c, &ts); err != nil {
			r.t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %v", c, time.Unix(ts, 0).Sub(start).Minutes()))
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		r.t.Fatalf("%s = %q, want %q", table, got, want)
	}
}

func (r *monRig) counts() []control.ContainerGroup {
	s := &containerService{history: r.mon.History, now: r.clock.Now, log: r.mon.Log}
	groups := []control.ContainerGroup{
		{Kind: control.ContainerKindOwn, Name: "web", Containers: []control.ContainerSummary{{Name: "web-app-1"}, {Name: "web-db-1"}}},
		{Kind: control.ContainerKindForeign, Name: "web", Containers: []control.ContainerSummary{{Name: "web-app-1"}}},
	}
	s.countRestarts(r.t.Context(), groups)
	return groups
}

// The first attempt restarts the failed container, the later ones the whole stack. The count per container
// outlives the repair record, which ends after an hour without a failure, and covers seven days.
func TestHistoryCountsTheRestartsOfEachContainer(t *testing.T) {
	r := newMonRig(t)
	rt := r.withHistory()
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.poll(30 * time.Second)
	r.setApp("exited")
	r.poll(30 * time.Second)
	t0 := r.clock.now
	r.pollUntil(t0.Add(7 * time.Minute))
	r.setApp("running")
	r.pollUntil(t0.Add(2 * time.Hour))
	if r.repair() != nil {
		t.Fatalf("the repair record is still there: %+v", r.repair())
	}
	r.wantRows(rt, "container_failures", t0, "web-app-1 0")
	r.wantRows(rt, "container_repairs", t0, "web-app-1 1", "web-app-1 6", "web-db-1 6")
	own, foreign := r.counts()[0], r.counts()[1]
	if *own.QhostRestarts != 3 || *own.Containers[0].QhostRestarts != 2 || *own.Containers[1].QhostRestarts != 1 || *foreign.QhostRestarts != 0 {
		t.Fatalf("counts: own %d, app %d, db %d, foreign %d", *own.QhostRestarts, *own.Containers[0].QhostRestarts,
			*own.Containers[1].QhostRestarts, *foreign.QhostRestarts)
	}
	r.clock.now = t0.AddDate(0, 0, 7).Add(5 * time.Minute)
	if n := *r.counts()[0].QhostRestarts; n != 2 {
		t.Fatalf("after seven days %d restarts count", n)
	}
	r.mon.History = nil
	if g := r.counts()[0]; g.QhostRestarts != nil || g.Containers[0].QhostRestarts != nil {
		t.Fatal("restarts are counted without a history")
	}
}

// Each container is recorded once per failure of the stack, also one that fails later, and a start of the service
// during the failure records nothing anew.
func TestHistoryRecordsEachFailedContainerOncePerFailure(t *testing.T) {
	r := newMonRig(t)
	rt := r.withHistory()
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.poll(30 * time.Second)
	r.setApp("exited")
	r.poll(30 * time.Second)
	t0 := r.clock.now
	r.poll(30 * time.Second)
	r.restart()
	r.poll(30 * time.Second)
	r.dock.list[1].State = "exited"
	r.poll(time.Minute)
	r.poll(time.Minute)
	r.wantRows(rt, "container_failures", t0, "web-app-1 0", "web-db-1 2")
	r.setApp("running")
	r.dock.list[1].State = "running"
	r.poll(time.Minute)
	r.poll(time.Minute)
	r.wantEvents(1, 1)
	r.setApp("exited")
	r.poll(time.Minute)
	r.wantRows(rt, "container_failures", t0, "web-app-1 0", "web-db-1 2", "web-app-1 6")
}
