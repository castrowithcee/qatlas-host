package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func abortHandlers(seen *[]json.RawMessage, changes control.SourceChangesResult) fakeHandlers {
	return fakeHandlers{
		control.SourceChangesCommand: func(json.RawMessage) any { return changes },
		control.SourceAbortCommand: func(raw json.RawMessage) any {
			*seen = append(*seen, raw)
			return control.SourceAbortResult{Path: "/srv/stacks", Operation: changes.Operation}
		},
	}
}

var openMergeChanges = control.SourceChangesResult{Path: "/srv/stacks", Operation: "merge", Changes: []control.SourceChange{
	{Path: "db/notes.txt", Kind: "new", Stack: "db"}, {Path: "web/.env", Kind: "conflict", Stack: "web"}}}

func TestSourceAbortSendsTheConflictItReadAndWarns(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(abortHandlers(&seen, openMergeChanges), []string{"/srv/stacks"}, "web"))

	// without a terminal and without --yes nothing is sent, and the preview says what is lost
	code, _, stderr := run(t, "source", "abort", "/srv/stacks")
	if code == 0 || len(seen) != 0 {
		t.Fatalf("code %d, calls %v, stderr %q", code, seen, stderr)
	}
	for _, want := range []string{"open merge", "web/.env", "resolution you made by hand", "not versioned"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the preview lacks %q: %q", want, stderr)
		}
	}
	if strings.Contains(stderr, "db/notes.txt") {
		t.Errorf("the preview names a change that is no conflict: %q", stderr)
	}

	code, stdout, stderr := run(t, "source", "abort", "/srv/stacks", "--yes", "--output", "json")
	var res struct{ Path, Operation string }
	if err := json.Unmarshal([]byte(stdout), &res); code != 0 || err != nil || res.Operation != "merge" {
		t.Fatalf("abort: code %d, stdout %q, stderr %q, err %v", code, stdout, stderr, err)
	}
	if want := `{"path":"/srv/stacks","operation":"merge","files":["web/.env"]}`; len(seen) != 1 || string(seen[0]) != want {
		t.Fatalf("abort arguments = %s", seen)
	}
}

func TestSourceAbortRefusesAFolderWithoutAConflictAndBadArguments(t *testing.T) {
	var seen []json.RawMessage
	svc := startFakeService(t, withStatus(abortHandlers(&seen, control.SourceChangesResult{Path: "/srv/stacks",
		Changes: []control.SourceChange{{Path: "web/.env", Kind: "modified", Stack: "web"}}}), []string{"/srv/stacks"}, "web"))

	code, _, stderr := run(t, "source", "abort", "/srv/stacks", "--yes")
	if code == 0 || !strings.Contains(stderr, "no open merge") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, args := range [][]string{{"source", "abort"}, {"source", "abort", "/srv/stacks", "web/.env"}, {"source", "abort", "web"}} {
		if code, _, stderr := run(t, args...); code == 0 || stderr == "" {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
	if svc.count(control.SourceAbortCommand) != 0 {
		t.Fatal("the service was asked to abort")
	}
}

func TestSourceChangesShowsTheOperation(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(abortHandlers(&seen, openMergeChanges), []string{"/srv/stacks"}, "web"))
	code, stdout, _ := run(t, "source", "changes", "/srv/stacks")
	if code != 0 || !strings.Contains(stdout, "OPERATION       merge") || !strings.Contains(stdout, "conflict") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}
