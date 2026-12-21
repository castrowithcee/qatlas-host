package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/runwait"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// noWaitDeploy is a deploy service without a run in progress.
func noWaitDeploy(context.Context, localipc.ServiceEndpoint) error { return nil }

// waitUpTo makes the self-update wait on the fake service for at most limit.
func waitUpTo(limit time.Duration) func(context.Context, localipc.ServiceEndpoint, io.Writer) error {
	return func(ctx context.Context, ep localipc.ServiceEndpoint, notice io.Writer) error {
		return runwait.Wait(ctx, ep, testwait.Scale(limit), notice)
	}
}

func newDeployUpdateHost(t *testing.T) *fakeHost {
	t.Helper()
	signer := releasetest.NewSigner(t)
	return useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0", true)
}

func TestSelfUpdateWaitsForTheRunBeforeItReplacesAFile(t *testing.T) {
	h := newDeployUpdateHost(t)
	var looks atomic.Int32
	startFakeService(t, statusOfRuns(1, &looks))
	selfUpdate.waitNoRun = waitUpTo(10 * time.Second)
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code != 0 || strings.Count(stderr, "Waiting for the run of the stack web") != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.HasSuffix(h.program(t), "# new program v0.2.0\n") || len(h.restarted()) != 2 {
		t.Fatalf("program %q, restarted %v", h.program(t), h.restarted())
	}
}

func TestSelfUpdateChangesNothingWhenARunStillWorksAfterTheLimit(t *testing.T) {
	h := newDeployUpdateHost(t)
	var looks atomic.Int32
	startFakeService(t, statusOfRuns(1<<30, &looks))
	selfUpdate.waitNoRun = waitUpTo(time.Second)
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code == 0 || !strings.Contains(stderr, "a run of the stack web is still in progress") || !strings.Contains(stderr, "qhost stack runs web") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if h.program(t) != "old program" || len(h.calls) != 0 {
		t.Fatalf("the update changed the host: program %q, calls %v", h.program(t), h.calls)
	}
	if body, err := os.ReadFile(h.deployUnit); err != nil || string(body) != "old deploy unit" {
		t.Fatalf("deploy unit %q, %v", body, err)
	}
}

func TestSelfUpdateWaitsForTheDeployServiceOfEveryInstance(t *testing.T) {
	h := newDeployUpdateHost(t)
	setUpInstances(t, h.dir, "alice", "bob")
	useRefresh(t, h, "")
	var waited []string
	selfUpdate.waitNoRun = func(_ context.Context, ep localipc.ServiceEndpoint, _ io.Writer) error {
		waited = append(waited, filepath.Base(ep.Dir))
		return nil
	}
	if code, _, stderr := run(t, "update", "--yes", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	want := []string{filepath.Base(serviceEndpoint().Dir), filepath.Base(instanceOf(t, "alice").Endpoint().Dir), filepath.Base(instanceOf(t, "bob").Endpoint().Dir)}
	if strings.Join(waited, " ") != strings.Join(want, " ") {
		t.Fatalf("waited %v, want %v", waited, want)
	}
}

func TestSelfUpdateWithoutADeployServiceDoesNotWait(t *testing.T) {
	newUpdateHost(t)
	selfUpdate.waitNoRun = func(context.Context, localipc.ServiceEndpoint, io.Writer) error {
		t.Error("waited without a deploy service")
		return nil
	}
	if code, _, stderr := run(t, "update", "--yes", "--confirm"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

// The restart that grants a bound folder runs before every command as root, so a run keeps the entry open for the
// next command instead of delaying this one.
func TestRepairBoundLeavesTheEntryOpenWhileARunIsInProgress(t *testing.T) {
	d := useFolderHost(t)
	state := useStateDir(t)
	dir := filepath.Join(t.TempDir(), "stacks")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"version":1,"url":"git@example.invalid:team/stacks.git","dir":"` + dir + `"}`
	if err := os.WriteFile(filepath.Join(state, "stacks-repo.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	var notice strings.Builder
	folders.busyStack = func(context.Context) string { return "web" }
	if err := folders.repairBound(context.Background(), &notice); err != nil || d.dropIn(t) != "" || len(d.cmds) != 0 || d.idleWaits != 0 {
		t.Fatalf("during a run: %v, drop-in %q, commands %v, waits %d", err, d.dropIn(t), d.cmds, d.idleWaits)
	}
	if !strings.Contains(notice.String(), "stack web") {
		t.Fatalf("notice %q", notice.String())
	}
	folders.busyStack = func(context.Context) string { return "" }
	if err := folders.repairBound(context.Background(), io.Discard); err != nil || !strings.Contains(d.dropIn(t), dir) || len(d.cmds) == 0 {
		t.Fatalf("after the run: %v, drop-in %q, commands %v", err, d.dropIn(t), d.cmds)
	}
}
