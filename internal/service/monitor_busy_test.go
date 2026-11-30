package service

import (
	"github.com/castrowithcee/qatlas-kit/docker"

	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// manualAction makes the next list run wholly inside an action of the stack: the slot is claimed and given up
// between the two snapshots, and the list shows the app stopped.
func manualAction(r *monRig, appState string) {
	r.dock.onList = func() {
		r.eng.claims["web"] += 2
		r.setApp(appState)
		r.dock.onList = nil
	}
}

func TestMonitorIgnoresAReadingThatAnActionOverlapped(t *testing.T) {
	for _, state := range []string{"exited", "restarting"} {
		t.Run(state, func(t *testing.T) {
			r := newMonRig(t)
			r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
			r.poll(30 * time.Second)
			manualAction(r, state)
			r.poll(30 * time.Second)
			r.setApp("running")
			r.poll(30 * time.Second)
			r.pollUntil(r.clock.now.Add(30 * time.Minute))
			r.wantEvents(0, 0)
			if st := r.eng.states["web"]; st.Failure != nil || st.Repair != nil || len(r.eng.repairs) != 0 || len(r.dock.restarted) != 0 {
				t.Fatalf("state %+v, repairs %+v, restarted %v", st, r.eng.repairs, r.dock.restarted)
			}
		})
	}
}

func TestMonitorCountsAFailureAfterTheAction(t *testing.T) {
	r := newMonRig(t)
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.poll(30 * time.Second)
	manualAction(r, "running")
	r.poll(30 * time.Second)
	// the next reading, with no action in between, judges as always
	r.setApp("exited")
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	r.pollUntil(r.clock.now.Add(time.Minute))
	if len(r.eng.repairs) != 1 {
		t.Fatalf("repairs %+v", r.eng.repairs)
	}
}

func TestMonitorIgnoresTheOverlappedReadingInTheObservation(t *testing.T) {
	r := newMonRig(t)
	r.eng.now = func() time.Time { return r.clock.now }
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	r.poll(30 * time.Second)
	st := r.eng.states["web"]
	st.Observe = &engine.Observation{Run: "20260504T025500Z-00000001", From: st.Deployed, Commit: st.Deployed,
		Backup: "20260504T025400Z-00000002", Since: r.clock.now, Until: r.clock.now.Add(time.Hour)}
	r.eng.states["web"] = st
	manualAction(r, "exited")
	r.poll(30 * time.Second)
	r.setApp("running")
	r.pollUntil(r.clock.now.Add(20 * time.Minute))
	r.wantEvents(0, 0)
	if len(r.eng.rollbacks) != 0 || len(r.eng.repairs) != 0 {
		t.Fatalf("rollbacks %v, repairs %+v", r.eng.rollbacks, r.eng.repairs)
	}
}
