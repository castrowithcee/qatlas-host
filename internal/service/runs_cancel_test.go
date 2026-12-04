package service_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// pullFailsOnCancel is a fakeDeployer whose pull fails when its context ends, as a real one does.
type pullFailsOnCancel struct{ *fakeDeployer }

func (d pullFailsOnCancel) Pull(ctx context.Context, st stacks.Stack, env map[string]string, log *engine.Log) error {
	if err := d.fakeDeployer.Pull(ctx, st, env, log); err != nil {
		return err
	}
	return ctx.Err()
}

func cancelArgs() control.CancelArgs { return control.CancelArgs{Stack: "plain-stack"} }

func TestCancelEndsTheRunAndTheRefusalNamesIt(t *testing.T) {
	d := &fakeDeployer{}
	h := bound(t, pullFailsOnCancel{d})
	entered, release := d.hold()
	defer release()
	var dep control.DeployResult
	if err := h.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, &dep); err != nil {
		t.Fatal(err)
	}
	<-entered
	// Every refusal of a stack that a run holds names the way out, not only the one of deploy.
	for name, err := range map[string]error{
		"deploy":     h.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, nil),
		"secret set": h.call(control.SecretSetCommand, control.SecretSetArgs{Stack: "plain-stack", Key: "OK_KEY", Value: fakeSecretValue}, nil),
	} {
		wantCode(t, err, control.CodeRunActive)
		if !strings.Contains(err.Error(), "qhost stack cancel plain-stack") {
			t.Fatalf("%s: refusal does not name the way out: %v", name, err)
		}
	}
	var res control.CancelResult
	if err := h.call(control.CancelCommand, cancelArgs(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Stack != "plain-stack" || res.Run != dep.ID {
		t.Fatalf("cancel = %+v, run %s", res, dep.ID)
	}
	r := waitRun(t, h, dep.ID)
	if r.Result != engine.ResultFailed || !strings.HasPrefix(r.Error, engine.CauseCancelled+": ") {
		t.Fatalf("run = %+v", r)
	}
	wantCode(t, h.call(control.CancelCommand, cancelArgs(), nil), control.CodeNoRun)
}

func TestCancelRefusesWithoutRunAndKeepsTheWaitForOtherWork(t *testing.T) {
	h := bound(t, &fakeDeployer{})
	wantCode(t, h.call(control.CancelCommand, cancelArgs(), nil), control.CodeNoRun)
	wantCode(t, h.call(control.CancelCommand, control.CancelArgs{Stack: "no-such"}, nil), control.CodeNoRun)
	wantCode(t, h.call(control.CancelCommand, map[string]string{"x": "y"}, nil), control.CodeBadRequest)

	f := &fakeBackups{block: make(chan struct{}), entered: make(chan struct{}, 2)}
	bh := backupHarness(t, f)
	done := make(chan error, 1)
	go func() { done <- bh.call(control.BackupCreateCommand, control.BackupArgs{Stack: "plain-stack"}, nil) }()
	<-f.entered
	err := bh.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, nil)
	wantCode(t, err, control.CodeRunActive)
	if strings.Contains(err.Error(), "cancel") {
		t.Fatalf("work without a run offers a cancel: %v", err)
	}
	wantCode(t, bh.call(control.CancelCommand, cancelArgs(), nil), control.CodeNoRun)
	close(f.block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// rollbackHoldDeployer fails the first check and holds the second, which is the check of the rollback, once
// armed; before that every check passes.
type rollbackHoldDeployer struct {
	fakeDeployer
	armed   atomic.Bool
	checks  atomic.Int32
	entered chan struct{}
	block   chan struct{}
}

func (d *rollbackHoldDeployer) Check(ctx context.Context, _ stacks.Stack, _ *engine.Log) error {
	if !d.armed.Load() {
		return nil
	}
	if d.checks.Add(1) == 1 {
		return errors.New("the demo check failed")
	}
	d.entered <- struct{}{}
	<-d.block
	return nil
}

func TestCancelIsRefusedWhileTheRunRollsBack(t *testing.T) {
	d := &rollbackHoldDeployer{entered: make(chan struct{}, 1), block: make(chan struct{})}
	h := bound(t, d)
	d.armed.Store(true)
	var dep control.DeployResult
	if err := h.call(control.DeployCommand, control.DeployArgs{Stack: "plain-stack"}, &dep); err != nil {
		t.Fatal(err)
	}
	<-d.entered
	err := h.call(control.CancelCommand, cancelArgs(), nil)
	wantCode(t, err, control.CodeRollbackRunning)
	if !strings.Contains(err.Error(), "rollback in progress") {
		t.Fatalf("err = %v", err)
	}
	close(d.block)
	if r := waitRun(t, h, dep.ID); r.Result != engine.ResultRolledBack || strings.Contains(r.Error, engine.CauseCancelled) {
		t.Fatalf("run = %+v", r)
	}
}
