package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var (
	mergeHeadID   = strings.Repeat("b", 40)
	checkedOutID  = strings.Repeat("a", 40)
	openMergeRead = control.SourceChangesResult{Path: "/srv/stacks", Operation: "merge", Head: checkedOutID, MergeHead: mergeHeadID,
		Changes: []control.SourceChange{{Path: "web/.env", Kind: "conflict", Stack: "web"}}}
)

func mergeFlowHandlers(seen *[]json.RawMessage, changes control.SourceChangesResult) fakeHandlers {
	return fakeHandlers{
		control.SourceChangesCommand: func(json.RawMessage) any { return changes },
		control.SourceResolveCommand: func(raw json.RawMessage) any {
			*seen = append(*seen, raw)
			return control.SourceResolveResult{Path: "/srv/stacks", File: "web/.env", Take: "mine"}
		},
		control.SourceCommitMergeCommand: func(raw json.RawMessage) any {
			*seen = append(*seen, raw)
			return control.SourceCommitMergeResult{Path: "/srv/stacks", Commit: strings.Repeat("c", 40)}
		},
	}
}

func TestSourceResolveBindsToTheMergeItReadAndAsksFirst(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(mergeFlowHandlers(&seen, openMergeRead), []string{"/srv/stacks"}, "web"))

	// without a terminal and without --yes nothing is sent, and the preview says what the choice does
	code, _, stderr := run(t, "source", "resolve", "/srv/stacks", "web/.env", "--take", "mine")
	if code == 0 || len(seen) != 0 || !strings.Contains(stderr, "--take mine") || !strings.Contains(stderr, "replaced") {
		t.Fatalf("code %d, calls %v, stderr %q", code, seen, stderr)
	}
	code, stdout, stderr := run(t, "source", "resolve", "/srv/stacks", "web/.env", "--take", "mine", "--yes", "--output", "json")
	want := `{"path":"/srv/stacks","file":"web/.env","take":"mine","head":"` + checkedOutID + `","merge_head":"` + mergeHeadID + `"}`
	if code != 0 || len(seen) != 1 || string(seen[0]) != want || !strings.Contains(stdout, `"take"`) {
		t.Fatalf("code %d, stdout %q, stderr %q, arguments %s", code, stdout, stderr, seen)
	}
}

func TestSourceResolveRefusesWithoutAMergeAndForBadArguments(t *testing.T) {
	var seen []json.RawMessage
	rebase := control.SourceChangesResult{Path: "/srv/stacks", Operation: "rebase", Changes: openMergeRead.Changes}
	svc := startFakeService(t, withStatus(mergeFlowHandlers(&seen, rebase), []string{"/srv/stacks"}, "web"))
	code, _, stderr := run(t, "source", "resolve", "/srv/stacks", "web/.env", "--take", "mine", "--yes")
	if code == 0 || !strings.Contains(stderr, "qhost source abort") {
		t.Fatalf("rebase: code %d, stderr %q", code, stderr)
	}
	for _, args := range [][]string{
		{"source", "resolve", "/srv/stacks", "web/.env"},
		{"source", "resolve", "/srv/stacks", "web/.env", "--take", "ours", "--yes"},
		{"source", "resolve", "/srv/stacks", "--take", "mine", "--yes"},
	} {
		if code, _, stderr := run(t, args...); code == 0 || stderr == "" {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
	if svc.count(control.SourceResolveCommand) != 0 {
		t.Fatal("the service was asked to resolve")
	}
}

func TestSourceCommitMergeTakesTheCommitsAsFlagsAndAsksFirst(t *testing.T) {
	var seen []json.RawMessage
	svc := startFakeService(t, withStatus(mergeFlowHandlers(&seen, openMergeRead), []string{"/srv/stacks"}, "web"))

	for _, args := range [][]string{
		{"source", "commit-merge", "/srv/stacks", "--head", checkedOutID},
		{"source", "commit-merge", "/srv/stacks", "--head", checkedOutID, "--merge-head", mergeHeadID},
	} {
		if code, _, stderr := run(t, args...); code == 0 || stderr == "" {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
	if svc.count(control.SourceCommitMergeCommand) != 0 {
		t.Fatal("the service was asked without --yes or a flag")
	}
	code, stdout, stderr := run(t, "source", "commit-merge", "/srv/stacks", "--head", checkedOutID, "--merge-head", mergeHeadID, "--yes", "--output", "json")
	var args control.SourceCommitMergeArgs
	if err := json.Unmarshal(seen[0], &args); code != 0 || err != nil || args.Head != checkedOutID || args.MergeHead != mergeHeadID || args.Path != "/srv/stacks" {
		t.Fatalf("code %d, stdout %q, stderr %q, arguments %s", code, stdout, stderr, seen)
	}
	if !strings.Contains(stdout, strings.Repeat("c", 40)) {
		t.Fatalf("stdout %q lacks the commit", stdout)
	}
}

func TestSourceChangesShowsTheCommitsOfAnOpenMerge(t *testing.T) {
	var seen []json.RawMessage
	startFakeService(t, withStatus(mergeFlowHandlers(&seen, openMergeRead), []string{"/srv/stacks"}, "web"))
	code, stdout, _ := run(t, "source", "changes", "/srv/stacks")
	if code != 0 || !strings.Contains(stdout, checkedOutID) || !strings.Contains(stdout, mergeHeadID) {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
	_, stdout, _ = run(t, "source", "changes", "/srv/stacks", "--output", "json")
	if !strings.Contains(stdout, `"merge_head"`) {
		t.Fatalf("stdout %q", stdout)
	}
}
