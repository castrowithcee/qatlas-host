package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runwait"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// statusOfRuns answers the status with a run of the stack web in progress for the first busy looks.
func statusOfRuns(busy int32, looks *atomic.Int32) fakeHandlers {
	return fakeHandlers{control.StatusCommand: func(json.RawMessage) any {
		web := control.StackStatus{Name: "web"}
		if looks.Add(1) <= busy {
			web.ActiveRun = "20260102T030405Z-0000abcd"
		}
		return control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "db", Busy: "backup"}, web}}}
	}}
}

func TestWaitForNoRunWaitsForTheRunToEnd(t *testing.T) {
	var looks atomic.Int32
	startFakeService(t, statusOfRuns(1, &looks))
	var notice strings.Builder
	if err := waitForNoRunAt(context.Background(), serviceEndpoint(), testwait.Scale(10*time.Second), &notice); err != nil {
		t.Fatal(err)
	}
	if strings.Count(notice.String(), "Waiting for the run of the stack web") != 1 {
		t.Fatalf("notice %q", notice.String())
	}
	if n := looks.Load(); n != 3 {
		t.Fatalf("%d looks, want the one with the run and two without", n)
	}
}

func TestWaitForNoRunNamesTheStackThatStillRuns(t *testing.T) {
	var looks atomic.Int32
	startFakeService(t, statusOfRuns(1<<30, &looks))
	err := waitForNoRunAt(context.Background(), serviceEndpoint(), testwait.Scale(time.Second), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "run of the stack web is still in progress") {
		t.Fatalf("err = %v", err)
	}
}

func TestWaitForNoRunWithoutAServiceReturnsAtOnce(t *testing.T) {
	if err := waitForNoRunAt(context.Background(), channeltest.Absent(t), time.Minute, io.Discard); err != nil {
		t.Fatal(err)
	}
}

// A restart that a run stands in the way of changes nothing, so the same command works once the run has ended.
func TestGrantAndRevokeLeaveTheDropInWhileARunIsInProgress(t *testing.T) {
	d := useFolderHost(t)
	first, second := filepath.Join(t.TempDir(), "first"), t.TempDir()
	ctx := context.Background()
	d.runErr = errors.New("a run is in progress")
	if err := folders.grant(ctx, first, true, &strings.Builder{}); !errors.Is(err, d.runErr) || d.dropIn(t) != "" || len(d.cmds) != 0 {
		t.Fatalf("grant during a run: %v, drop-in %q, commands %v", err, d.dropIn(t), d.cmds)
	}
	d.runErr = nil
	for _, dir := range []string{first, second} {
		if err := folders.grant(ctx, dir, false, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
	}
	before, waits := d.dropIn(t), d.idleWaits
	if err := folders.grant(ctx, first, false, &strings.Builder{}); err != nil || d.idleWaits != waits {
		t.Fatalf("a grant without a change: %v, %d waits, want %d", err, d.idleWaits, waits)
	}
	d.cmds, d.runErr = nil, errors.New("a run is in progress")
	if err := folders.revoke(ctx, first, folderAccess{dropIn: true}); !errors.Is(err, d.runErr) || d.dropIn(t) != before || len(d.cmds) != 0 {
		t.Fatalf("revoke during a run: %v, drop-in %q, commands %v", err, d.dropIn(t), d.cmds)
	}
	d.runErr = nil
	if err := folders.revoke(ctx, first, folderAccess{dropIn: true}); err != nil || strings.Contains(d.dropIn(t), first) || len(d.cmds) != 2 {
		t.Fatalf("revoke: %v, drop-in %q, commands %v", err, d.dropIn(t), d.cmds)
	}
}

func TestBusyLooksOnceAndNamesTheStack(t *testing.T) {
	var looks atomic.Int32
	startFakeService(t, statusOfRuns(1, &looks))
	if got := runwait.Busy(context.Background(), serviceEndpoint()); got != "web" {
		t.Fatalf("busy = %q", got)
	}
	if got := runwait.Busy(context.Background(), serviceEndpoint()); got != "" || looks.Load() != 2 {
		t.Fatalf("busy = %q after %d looks", got, looks.Load())
	}
	if got := runwait.Busy(context.Background(), channeltest.Absent(t)); got != "" {
		t.Fatalf("busy without a service = %q", got)
	}
}

// A service that takes the connection but answers nothing, as a deploy service that fails at its start.
func TestWaitAnsweredDoesNotHoldARepairBackWhenTheServiceDoesNotAnswer(t *testing.T) {
	ep := channeltest.Endpoint(t)
	l, err := ep.Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	if err := runwait.WaitAnswered(context.Background(), ep, testwait.Scale(10*time.Second), io.Discard); err != nil {
		t.Fatalf("answered: %v", err)
	}
	if err := runwait.Wait(context.Background(), ep, time.Second, io.Discard); err == nil || !strings.Contains(err.Error(), "does not tell") {
		t.Fatalf("strict: %v", err)
	}
}
