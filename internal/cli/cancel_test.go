package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// pullHoldDeployer holds every pull until its run is cancelled.
type pullHoldDeployer struct {
	okDeployer
	entered chan struct{}
}

func (d *pullHoldDeployer) Pull(ctx context.Context, _ stacks.Stack, _ map[string]string, _ *engine.Log) error {
	select {
	case d.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func startHeldRun(t *testing.T) {
	t.Helper()
	d := &pullHoldDeployer{entered: make(chan struct{}, 1)}
	startBound(t, d)
	// The poll after the binding starts the runs; a pull that waits for a cancel holds them.
	select {
	case <-d.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the run did not start")
	}
}

func TestCancelNeedsYesWithoutTerminal(t *testing.T) {
	startHeldRun(t)
	code, stdout, stderr := run(t, "stack", "cancel", "plain-stack", "--agent")
	if code == 0 || stdout != "" || !strings.Contains(stderr, "--yes") {
		t.Fatalf("without --yes: %d %q %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, "stack", "cancel", "plain-stack", "--yes"); code != 0 {
		t.Fatalf("with --yes: %d %q", code, stderr)
	}
}

func TestCancelEndsTheRun(t *testing.T) {
	startHeldRun(t)
	code, out, stderr := run(t, "stack", "cancel", "plain-stack", "--yes", "--output", "json")
	if code != 0 || !strings.Contains(out, `"cancelled": true`) && !strings.Contains(out, `"cancelled":true`) {
		t.Fatalf("cancel: %d %q %q", code, out, stderr)
	}
	for deadline := testwait.Deadline(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		_, runs, _ := run(t, "stack", "runs", "plain-stack")
		if strings.Contains(runs, engine.ResultFailed) && strings.Contains(runs, engine.CauseCancelled+": ") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("runs = %s", runs)
		}
	}
	code, _, stderr = run(t, "stack", "cancel", "plain-stack", "--yes")
	if code == 0 || !strings.Contains(stderr, "no run in progress") {
		t.Fatalf("second cancel: %d %q", code, stderr)
	}
}

func TestCancelFailureNamesTheNextStep(t *testing.T) {
	for code, want := range map[string]string{
		control.CodeUnknownCommand:  "too old",
		control.CodeNoRun:           "no run in progress",
		control.CodeRollbackRunning: "rollback in progress",
	} {
		var f *cli.Failure
		err := cancelFailure(control.NewError(code, "no run in progress, rollback in progress"))
		if !errors.As(err, &f) || !strings.Contains(f.Message, want) || f.NextStep == "" {
			t.Errorf("%s: %v", code, err)
		}
	}
	other := errors.New("other")
	if cancelFailure(other) != other {
		t.Error("an unrelated error changed")
	}
}
