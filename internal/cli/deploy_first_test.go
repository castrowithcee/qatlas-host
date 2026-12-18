package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stoppedDeploy is a service whose stack is stopped and was never deployed; firsts counts the first runs.
func stoppedDeploy(t *testing.T) (svc *fakeService, firsts *int) {
	t.Helper()
	firsts = new(int)
	return startFakeService(t, fakeHandlers{control.DeployCommand: func(raw json.RawMessage) any {
		var a control.DeployArgs
		_ = json.Unmarshal(raw, &a)
		if !a.First {
			return control.NewError(control.CodeStackStopped, "stopped")
		}
		*firsts++
		return control.DeployResult{ID: "20260102T030405Z-0123abcd", Stack: a.Stack, Commit: "abc"}
	}}), firsts
}

func TestDeployStartsTheFirstRunOfAStoppedStackForAPersonOnly(t *testing.T) {
	svc, firsts := stoppedDeploy(t)
	if code, _, stderr := run(t, "stack", "deploy", "shop"); code != 0 || *firsts != 1 || svc.count(control.DeployCommand) != 2 {
		t.Fatalf("code %d, first runs %d, stderr %q", code, *firsts, stderr)
	}
	if code, _, stderr := run(t, "stack", "deploy", "shop", "--agent"); code == 0 || *firsts != 1 || !strings.Contains(stderr, "stopped") {
		t.Fatalf("an agent: code %d, first runs %d, stderr %q", code, *firsts, stderr)
	}
}

func TestSourceAddStoppedBindsTheStacksStoppedAndNamesTheWayOn(t *testing.T) {
	useFolderHost(t)
	tree := newPermTree(t)
	var added control.SourceAddArgs
	h := addHandlers(localInspect(true))
	bind := h[control.SourceAddCommand]
	h[control.SourceAddCommand] = func(raw json.RawMessage) any {
		added = control.SourceAddArgs{}
		_ = json.Unmarshal(raw, &added)
		return bind(raw)
	}
	startFakeService(t, h)
	useStdin(t, strings.NewReader(""))
	code, _, stderr := run(t, "source", "add", tree.dir, "--stopped", "--yes")
	if code != 0 || !added.Stopped || !strings.Contains(stderr, "qhost backup restore-stack") || !strings.Contains(stderr, "qhost stack deploy") {
		t.Fatalf("code %d, args %+v, stderr %q", code, added, stderr)
	}
	if code, _, stderr = run(t, "source", "add", tree.dir, "--yes"); code != 0 || added.Stopped || strings.Contains(stderr, "stay stopped") {
		t.Fatalf("without the option: code %d, args %+v, stderr %q", code, added, stderr)
	}
}
