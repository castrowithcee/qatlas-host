package hostservice

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestProgramChangesAreReportedOncePerRunAndTheFirstLookOnlyLearns(t *testing.T) {
	r, dir := newSecRig(), t.TempDir()
	var rep programcheck.Report
	var w *securityWatch
	restart := func() {
		w = r.watch(t, dir)
		w.hooks.Programs = func(time.Time) (programcheck.Report, bool, error) { return rep, !rep.Started.IsZero(), nil }
	}
	changed := func(n int) programcheck.Program {
		return programcheck.Program{Path: fmt.Sprintf("/usr/bin/p%d", n), Package: "p", SHA256: fmt.Sprint(n)}
	}
	run := func(outcome programcheck.Outcome, programs ...programcheck.Program) {
		r.now = r.now.Add(24 * time.Hour)
		rep = programcheck.Report{Started: r.now, Finished: r.now, Outcome: outcome, Programs: programs}
		w.look(context.Background())
		w.look(context.Background())
	}
	open := func(want int) {
		t.Helper()
		list, err := w.store.OpenProgramFindings(context.Background())
		if err != nil || len(list) != want {
			t.Fatalf("%d open findings, %v, want %d", len(list), err, want)
		}
	}
	restart()
	// No baseline from a run that failed with nothing.
	run(programcheck.Failed)
	run(programcheck.Complete, changed(0))
	r.expect(t)
	open(1)

	var many []programcheck.Program
	for n := range 30 {
		many = append(many, changed(n))
	}
	run(programcheck.Incomplete, many...)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventProgramChanged || r.sent[0].Count != 29 || !strings.HasSuffix(r.sent[0].Detail, "; and 19 more") {
		t.Fatalf("sent %+v", r.sent)
	}
	r.sent = nil
	restart()
	w.look(context.Background())
	run(programcheck.Failed)
	open(30)
	r.expect(t)
	if c := w.programCheck(); c.Outcome != "failed" || c.Stale {
		t.Fatalf("check %+v", c)
	}
	r.now = r.now.Add(72 * time.Hour)
	if c := w.programCheck(); !c.Stale {
		t.Fatalf("check %+v", c)
	}
}
