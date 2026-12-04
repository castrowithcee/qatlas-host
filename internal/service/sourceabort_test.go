package service_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (h *harness) abort(dir, operation string, files ...string) (control.SourceAbortResult, error) {
	var res control.SourceAbortResult
	err := h.call(control.SourceAbortCommand, control.SourceAbortArgs{Path: dir, Operation: operation, Files: files}, &res)
	return res, err
}

// gitConflicts runs a git command that is expected to stop on a conflict.
func gitConflicts(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Demo", "GIT_AUTHOR_EMAIL=demo@example.test", "GIT_COMMITTER_NAME=Demo", "GIT_COMMITTER_EMAIL=demo@example.test"}
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git %v did not conflict: %s", args, out)
	}
}

// openMerge leaves a merge of a side branch open in the folder, conflicting at web/.env.
func openMerge(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "checkout", "-q", "-b", "side")
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=side\n"})
	gitIn(t, dir, "commit", "-q", "-a", "-m", "side")
	gitIn(t, dir, "checkout", "-q", "main")
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=main\n"})
	gitIn(t, dir, "commit", "-q", "-a", "-m", "main")
	gitConflicts(t, dir, "merge", "side")
}

func TestAbortListsTheConflictAndTakesTheFolderBack(t *testing.T) {
	h, dir := changesHarness(t)
	writeTree(t, dir, map[string]string{"web/secrets.env": "TOKEN=demo\n", "web/data/new.bin": "y"})
	openMerge(t, dir)
	before := headOf(t, dir)

	res, err := h.changes(dir)
	if err != nil || res.Operation != "merge" || len(res.Changes) != 1 || res.Changes[0].Kind != control.ChangeConflict || res.Changes[0].Path != "web/.env" {
		t.Fatalf("changes = %+v, %v", res, err)
	}
	// nothing is aborted unless the call names the conflict that was read
	_, err = h.abort(dir, "rebase", "web/.env")
	wantCode(t, err, control.CodeConflictChanged)
	_, err = h.abort(dir, "merge")
	wantCode(t, err, control.CodeConflictChanged)
	wantCode(t, func() error { _, err := h.abort(dir+"-other", "merge", "web/.env"); return err }(), control.CodeNoSuchSource)

	got, err := h.abort(dir, "merge", "web/.env")
	if err != nil || got.Operation != "merge" || got.Path != dir {
		t.Fatalf("abort = %+v, %v", got, err)
	}
	if headOf(t, dir) != before || fileText(t, filepath.Join(dir, "web/.env")) != "WEB_VERSION=main\n" {
		t.Fatal("the folder is not back at its state before the merge")
	}
	for file, want := range map[string]string{"web/secrets.env": "TOKEN=demo\n", "web/data/new.bin": "y"} {
		if fileText(t, filepath.Join(dir, file)) != want {
			t.Errorf("%s changed", file)
		}
	}
	if res, _ := h.changes(dir); len(res.Changes) != 0 || res.Operation != "" {
		t.Fatalf("still in conflict: %+v", res)
	}
	_, err = h.abort(dir, "merge", "web/.env")
	wantCode(t, err, control.CodeNoConflict)
}

func TestAbortRestoresUnmergedPathsAfterAConflictingStashPop(t *testing.T) {
	h, dir := changesHarness(t)
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=stashed\n"})
	gitIn(t, dir, "stash", "push", "-q", "web/.env")
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=moved\n"})
	gitIn(t, dir, "commit", "-q", "-a", "-m", "moved")
	gitConflicts(t, dir, "stash", "pop")

	res, err := h.changes(dir)
	if err != nil || res.Operation != "" || len(res.Changes) != 1 || res.Changes[0].Kind != control.ChangeConflict {
		t.Fatalf("changes = %+v, %v", res, err)
	}
	if _, err := h.abort(dir, "", "web/.env"); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, filepath.Join(dir, "web/.env")); got != "WEB_VERSION=moved\n" {
		t.Fatalf(".env = %q", got)
	}
	out, err := exec.Command("git", "-C", dir, "stash", "list").Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("the stash is gone: %q, %v", out, err)
	}
}

func TestAbortIsRootOnlyAndAClassChange(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	openMerge(t, dir)

	p.as(exampleAdmin)
	wantCode(t, func() error { _, err := h.abort(dir, "merge", "web/.env"); return err }(), control.CodeNotRoot)
	if res, err := h.changes(dir); err != nil || res.Operation != "merge" {
		t.Fatalf("an administrator reads the conflict: %+v, %v", res, err)
	}
	c, ok := seen.Load().Lookup(control.SourceAbortCommand)
	if !ok || c.Class != control.ClassChange || c.Scope != control.ScopeDeploy {
		t.Fatalf("abort = %+v, %v", c, ok)
	}
	p.as(0)
	if _, err := h.abort(dir, "merge", "web/.env"); err != nil {
		t.Fatal(err)
	}
}

func TestCommitAndDiscardNameTheWayOutOfAConflictOnly(t *testing.T) {
	h, dir := changesHarness(t)
	openMerge(t, dir)
	head := headOf(t, dir)

	_, err := h.commitPaths(dir, head, "web/.env")
	wantCode(t, err, control.CodeInvalid)
	if !strings.Contains(err.Error(), "qhost source abort") {
		t.Fatalf("commit refusal = %v", err)
	}
	_, err = h.discard(dir, "web/.env")
	wantCode(t, err, control.CodeInvalid)
	if !strings.Contains(err.Error(), "qhost source abort") {
		t.Fatalf("discard refusal = %v", err)
	}
	if _, err := h.abort(dir, "merge", "web/.env"); err != nil {
		t.Fatal(err)
	}
}
