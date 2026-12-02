package cli

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// readyDeployer ends every check not-ready while notReady is set.
type readyDeployer struct {
	okDeployer
	notReady atomic.Bool
}

func (d *readyDeployer) Check(context.Context, stacks.Stack, *engine.Log) error {
	if d.notReady.Load() {
		return fmt.Errorf("probe red: %w", engine.ErrNotReady)
	}
	return nil
}

func TestUpdateNotReadyExitsWithFour(t *testing.T) {
	dep := &readyDeployer{}
	startUpdate(t, dep)
	dep.notReady.Store(true)
	code, out, stderr := run(t, "stack", "update", "demo-stack", "--version", "1.3.0")
	if code != ExitNotReady || !strings.Contains(stderr, "1 of 1 stack(s) started but are not ready") || !strings.Contains(out, "not-ready") {
		t.Fatalf("not-ready update: %d %q %q", code, out, stderr)
	}
}

func TestRollbackNotReadyExitsWithFourAndPins(t *testing.T) {
	dep := &readyDeployer{}
	startUpdate(t, dep)
	code, out, stderr := run(t, "stack", "update", "demo-stack", "--output", "json")
	if code != 0 {
		t.Fatalf("update: %d %s", code, stderr)
	}
	id, _ := rowsOf(t, out)[0]["run"].(string)
	dep.notReady.Store(true)
	code, out, stderr = run(t, "stack", "rollback", "demo-stack", id, "--keep-data", "--yes", "--output", "json")
	if code != ExitNotReady || !strings.Contains(stderr, "not ready") || !strings.Contains(out, `"not-ready"`) || !strings.Contains(out, `"pinned":true`) {
		t.Fatalf("not-ready return: %d %q %q", code, out, stderr)
	}
}

func TestPromoteNotReadyExitsWithFour(t *testing.T) {
	steps := []control.PromoteStepInfo{{Variable: "APP_VERSION", From: "1.2.0", To: "1.3.0"}}
	promoteHosts(t, steps, control.PromoteRunResult{PromoteCheckResult: control.PromoteCheckResult{Stack: "prod", Steps: steps},
		Run: "20260102T030405Z-0123abcd", Result: "not-ready", Error: "the stack is started but not ready"})
	if code, _, stderr := run(t, "stack", "promote", "stage", "prod", "--confirm"); code != ExitNotReady || !strings.Contains(stderr, "not ready") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestSourceMoveNotReadyStaysMovedAndExitsWithFour(t *testing.T) {
	f := startMove(t, func(f *moveFake) { f.runResult = engine.ResultNotReady })
	out := f.move(t, ExitNotReady)
	if got := f.recorded(); strings.Join(got, ",") != "down,commit,deploy" {
		t.Fatalf("calls = %v", got)
	}
	if out.Result != moveMoved || !out.Moved || out.Location != f.target || out.RunResult != engine.ResultNotReady || len(out.Rollback) != 0 {
		t.Fatalf("output = %+v", out)
	}
}
