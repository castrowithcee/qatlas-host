package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// spaceDeployer adds the space look to the fake deployer and records what the run asked.
type spaceDeployer struct {
	*fakeDeployer
	warning string
	asked   []bool
	steps   func() []string // the steps done when the look happens
	before  []string
}

func (d *spaceDeployer) BackupSpace(_ context.Context, _ stacks.Stack, backup bool) string {
	d.asked = append(d.asked, backup)
	d.before = d.steps()
	return d.warning
}

func spaceRig(t *testing.T, warning string) (*rig, *spaceDeployer) {
	t.Helper()
	r := rollbackRig(t, "web")
	d := &spaceDeployer{fakeDeployer: r.dep, warning: warning, steps: func() []string { return r.dep.stepsOf("web") }}
	r.cfg.Deployer = d
	r.eng = r.start()
	return r, d
}

func TestLowSpaceWarnsInTheRunLogAndTheRunGoesOn(t *testing.T) {
	r, d := spaceRig(t, "little space for the backup: 1.0 KiB free")
	r.poll()
	wantSteps(t, r, "pull", "stop", "backup", "up", "check")
	st := r.stack("web")
	log := r.runLog(st)
	if st.Deployed != commit(2) || st.LastRun.Backup != backupID {
		t.Fatalf("web = %+v", st)
	}
	if !strings.Contains(log, "step backup space") || !strings.Contains(log, "warning: little space for the backup: 1.0 KiB free") {
		t.Fatalf("log:\n%s", log)
	}
	if len(d.asked) != 1 || !d.asked[0] || len(d.before) != 1 || d.before[0] != "pull" {
		t.Fatalf("asked %v after steps %v; want one look with a backup, after the pull and before the stop", d.asked, d.before)
	}
}

func TestEnoughSpaceLeavesNoWarning(t *testing.T) {
	r, _ := spaceRig(t, "")
	r.poll()
	if log := r.runLog(r.stack("web")); strings.Contains(log, "warning") || strings.Contains(log, "backup space") {
		t.Fatalf("log:\n%s", log)
	}
}

func TestFirstRunLooksWithoutABackup(t *testing.T) {
	r := newRig(t, "web")
	d := &spaceDeployer{fakeDeployer: r.dep, steps: func() []string { return nil }}
	r.cfg.Deployer = d
	r.eng = r.start()
	r.poll()
	if len(d.asked) != 1 || d.asked[0] {
		t.Fatalf("asked = %v, want one look without a backup", d.asked)
	}
}
