package service

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
)

const limitMiB = 1 << 20

// warnRig is a sampler of one container of the stack web that warns about limits; the container uses 900 MiB of a
// limit of 1000 MiB, and its process limit is 100.
type warnRig struct {
	*metricsRig
	warned []containermetrics.Notice
	c      docker.Container
}

func newWarnRig(t *testing.T) *warnRig {
	t.Helper()
	w := &warnRig{metricsRig: newMetricsRig(t)}
	w.c = w.container(hexID(1), 101, "web", "/srv/stacks/web", 0, 900*limitMiB)
	d := "sys/fs/cgroup/docker/" + hexID(1) + "/"
	w.put(d+"memory.max", "1048576000\n")
	w.put(d+"pids.max", "100\n")
	w.dock.list = []docker.Container{w.c}
	w.arm()
	return w
}

// arm gives the sampler its warning, as a restart of the service does with a fresh sampler on the same database.
func (w *warnRig) arm() {
	w.s.Limits = &limitsService{store: w.s.Store, now: w.clock.Now}
	w.s.Warn = func(n containermetrics.Notice) { w.warned = append(w.warned, n) }
	w.s.assessed = time.Time{}
}

func (w *warnRig) steps(n int) {
	for range n {
		w.step()
	}
}

func TestAContainerNearItsLimitIsReportedAfterTenMinutesAndOnlyOnce(t *testing.T) {
	w := newWarnRig(t)
	w.steps(10)
	if len(w.warned) != 0 {
		t.Fatalf("warned after 9 minutes: %+v", w.warned)
	}
	w.steps(1)
	if len(w.warned) != 1 || w.warned[0].Container.Container != "web-app-1" || w.warned[0].Near.Resource != containermetrics.Memory {
		t.Fatalf("warned = %+v", w.warned)
	}
	w.steps(20)
	if len(w.warned) != 1 {
		t.Fatalf("warned again while the situation lasts: %d", len(w.warned))
	}
}

func TestNoSecondWarningAfterARestartOfTheService(t *testing.T) {
	w := newWarnRig(t)
	w.steps(11)
	w.arm() // a new sampler on the same database knows nothing but the record
	w.steps(6)
	if len(w.warned) != 1 {
		t.Fatalf("warned = %d", len(w.warned))
	}
}

func TestAWarningComesAgainWhenTheContainerWasGoneAndIsNearAgain(t *testing.T) {
	w := newWarnRig(t)
	w.steps(11)
	w.dock.list = nil
	w.steps(16) // no reading for more than ten minutes: the container does not run, its situation is over
	w.dock.list = []docker.Container{w.c}
	w.steps(6)
	if len(w.warned) != 2 {
		t.Fatalf("warned = %d", len(w.warned))
	}
}

func TestARefusedProcessIsReportedAtOnceNotAtTheNextAssessment(t *testing.T) {
	w := newWarnRig(t)
	d := "sys/fs/cgroup/docker/" + hexID(1) + "/"
	w.put(d+"memory.current", "1048576\n")
	w.steps(1)
	w.put(d+"pids.events", "max 3\n")
	w.steps(1) // two minutes after the last assessment, less than the five of the rule
	if len(w.warned) != 1 || w.warned[0].Near.Resource != containermetrics.Processes || !w.warned[0].Near.Immediate || w.warned[0].Near.Hits != 3 {
		t.Fatalf("warned = %+v", w.warned)
	}
	w.steps(1)
	if len(w.warned) != 1 {
		t.Fatalf("warned again: %d", len(w.warned))
	}
}
