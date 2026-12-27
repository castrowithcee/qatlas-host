package engine

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func (d *fakeDeployer) StartExcept(ctx context.Context, st stacks.Stack, off []string, _ *Log) error {
	return d.do(ctx, "start-except "+strings.Join(off, ","), st)
}

func (d *fakeDeployer) CheckExcept(ctx context.Context, st stacks.Stack, off []string, _ *Log) error {
	return d.do(ctx, "check-except "+strings.Join(off, ","), st)
}

func TestARunThatFailsAtItsBackupLeavesStoppedContainersOff(t *testing.T) {
	for name, mark := range map[string]func(*testing.T, *rig){
		"through qhost": func(t *testing.T, r *rig) {
			if err := r.eng.UpdateStoppedContainers("web", []string{"c1"}, nil); err != nil {
				t.Fatal(err)
			}
		},
		"outside qhost": func(t *testing.T, r *rig) { markOutside(t, r, "web", false) },
	} {
		t.Run(name, func(t *testing.T) {
			r := rollbackRig(t, "web")
			mark(t, r)
			before := r.stack("web")
			off := strings.Join(before.StoppedContainers, ",")
			if before.Outside != nil {
				off = before.Outside.Containers[0].ID
			}
			r.dep.fail("backup", errBoom)
			r.poll()
			wantSteps(t, r, "pull", "stop", "backup", "stop", "start-except "+off, "check-except "+off)
			st := wantRolledBack(t, r, commit(1001))
			if !slices.Equal(st.StoppedContainers, before.StoppedContainers) || (st.Outside == nil) != (before.Outside == nil) {
				t.Fatalf("the mark is gone: %+v, before %+v", st, before)
			}
		})
	}
}

func TestARunThatFailsAfterItsBackupStartsTheWholeStack(t *testing.T) {
	r := rollbackRig(t, "web")
	markOutside(t, r, "web", false)
	r.dep.fail("check", errBoom)
	r.poll()
	wantSteps(t, r, "pull", "stop", "backup", "up", "check", "stop", "restore "+backupID, "up", "check")
	if st := wantRolledBack(t, r, commit(1001)); st.Outside != nil {
		t.Fatalf("the mark stayed: %+v", st.Outside)
	}
}
