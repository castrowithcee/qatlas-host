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

func (h *harness) resolve(dir, file, take, head, mergeHead string) error {
	return h.call(control.SourceResolveCommand, control.SourceResolveArgs{Path: dir, File: file, Take: take, Head: head, MergeHead: mergeHead}, nil)
}

func (h *harness) commitMerge(dir, head, mergeHead string) (control.SourceCommitMergeResult, error) {
	var res control.SourceCommitMergeResult
	err := h.call(control.SourceCommitMergeCommand, control.SourceCommitMergeArgs{Path: dir, Head: head, MergeHead: mergeHead, SudoUID: 1000}, &res)
	return res, err
}

// openTwoFileMerge leaves a merge open that conflicts at web/.env and db/.env.
func openTwoFileMerge(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "checkout", "-q", "-b", "side")
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=side\n", "db/.env": "WEB_VERSION=side\n"})
	gitIn(t, dir, "commit", "-q", "-a", "-m", "side")
	gitIn(t, dir, "checkout", "-q", "main")
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=main\n", "db/.env": "WEB_VERSION=main\n"})
	gitIn(t, dir, "commit", "-q", "-a", "-m", "main")
	gitConflicts(t, dir, "merge", "side")
}

func parentsOf(t *testing.T, dir, rev string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-list", "--parents", "-n", "1", rev).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(out))[1:]
}

func TestResolveFilesOneByOneAndCommitTheMergeWithTwoParents(t *testing.T) {
	h, dir := changesHarness(t)
	openTwoFileMerge(t, dir)
	res, err := h.changes(dir)
	if err != nil || res.Operation != "merge" || len(res.Changes) != 2 || res.Head != headOf(t, dir) || len(res.MergeHead) != 40 {
		t.Fatalf("changes = %+v, %v", res, err)
	}
	head, mergeHead := res.Head, res.MergeHead

	// a merge with an open path is not committed, and the answer names no path
	_, err = h.commitMerge(dir, head, mergeHead)
	wantCode(t, err, control.CodeInvalid)
	wantWay(t, err, "still to be resolved")
	if strings.Contains(err.Error(), "web/.env") {
		t.Fatalf("the answer names a path: %v", err)
	}

	// working is refused while the file has markers, and nothing changes
	wantCode(t, h.resolve(dir, "web/.env", "working", head, mergeHead), control.CodeInvalid)
	if err := h.resolve(dir, "web/.env", "mine", head, mergeHead); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, filepath.Join(dir, "web/.env")); got != "WEB_VERSION=main\n" {
		t.Fatalf("web/.env = %q", got)
	}
	wantCode(t, h.resolve(dir, "web/.env", "mine", head, mergeHead), control.CodeNotChanged)
	writeTree(t, dir, map[string]string{"db/.env": "WEB_VERSION=edited\n"})
	if err := h.resolve(dir, "db/.env", "working", head, mergeHead); err != nil {
		t.Fatal(err)
	}
	h.wantMergeCommitted(dir, head, mergeHead)
}

// wantMergeCommitted commits the merge and checks its two parents, its content and that nothing is open.
func (h *harness) wantMergeCommitted(dir, head, mergeHead string) {
	h.t.Helper()
	got, err := h.commitMerge(dir, head, mergeHead)
	if err != nil || got.Path != dir {
		h.t.Fatalf("commit-merge = %+v, %v", got, err)
	}
	if p := parentsOf(h.t, dir, "HEAD"); len(p) != 2 || p[0] != head || p[1] != mergeHead || headOf(h.t, dir) != got.Commit {
		h.t.Fatalf("parents = %v, head = %s", p, headOf(h.t, dir))
	}
	if fileText(h.t, filepath.Join(dir, "db/.env")) != "WEB_VERSION=edited\n" {
		h.t.Fatal("the resolution is not what is committed")
	}
	if res, _ := h.changes(dir); len(res.Changes) != 0 || res.Operation != "" || res.MergeHead != "" {
		h.t.Fatalf("still open: %+v", res)
	}
	_, err = h.commitMerge(dir, got.Commit, mergeHead)
	wantCode(h.t, err, control.CodeNoConflict)
}

func TestResolveAndCommitMergeAreBoundToTheCommitsThatWereRead(t *testing.T) {
	h, dir := changesHarness(t)
	openTwoFileMerge(t, dir)
	res, _ := h.changes(dir)
	other := strings.Repeat("a", 40)
	wantCode(t, h.resolve(dir, "web/.env", "mine", other, res.MergeHead), control.CodeHeadMoved)
	wantCode(t, h.resolve(dir, "web/.env", "mine", res.Head, other), control.CodeConflictChanged)
	wantCode(t, h.resolve(dir, "web/.env", "ours", res.Head, res.MergeHead), control.CodeInvalid)
	wantCode(t, h.resolve(dir, "web/.env", "mine", "main", res.MergeHead), control.CodeInvalid)
	if err := h.resolve(dir, "web/.env", "theirs", res.Head, res.MergeHead); err != nil {
		t.Fatal(err)
	}
	if err := h.resolve(dir, "db/.env", "theirs", res.Head, res.MergeHead); err != nil {
		t.Fatal(err)
	}
	_, err := h.commitMerge(dir, other, res.MergeHead)
	wantCode(t, err, control.CodeHeadMoved)
	_, err = h.commitMerge(dir, res.Head, other)
	wantCode(t, err, control.CodeConflictChanged)
	if headOf(t, dir) != res.Head {
		t.Fatal("a refused merge commit moved the branch")
	}
}

func TestCommitMergeRefusesAStackThatDoesNotLoad(t *testing.T) {
	h, dir := changesHarness(t)
	openTwoFileMerge(t, dir)
	res, _ := h.changes(dir)
	for _, f := range []string{"web/.env", "db/.env"} {
		if err := h.resolve(dir, f, "mine", res.Head, res.MergeHead); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(t, dir, map[string]string{"db/compose.yaml": "services: [broken\n"})
	_, err := h.commitMerge(dir, res.Head, res.MergeHead)
	wantCode(t, err, control.CodeUnreadable)
	if headOf(t, dir) != res.Head {
		t.Fatal("a refused merge commit moved the branch")
	}
}

func TestResolveRefusesARebase(t *testing.T) {
	h, dir := changesHarness(t)
	openMerge(t, dir)
	res, _ := h.changes(dir)
	gitIn(t, dir, "merge", "--abort")
	gitIn(t, dir, "checkout", "-q", "side")
	gitConflicts(t, dir, "rebase", "main")
	err := h.resolve(dir, "web/.env", "mine", res.Head, res.MergeHead)
	wantCode(t, err, control.CodeInvalid)
	wantWay(t, err, "qhost source abort")
}

func TestResolveAndCommitMergeAreRootOnly(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	openTwoFileMerge(t, dir)
	res, _ := h.changes(dir)

	p.as(exampleAdmin)
	wantCode(t, h.resolve(dir, "web/.env", "mine", res.Head, res.MergeHead), control.CodeNotRoot)
	_, err := h.commitMerge(dir, res.Head, res.MergeHead)
	wantCode(t, err, control.CodeNotRoot)
	for _, name := range []string{control.SourceResolveCommand, control.SourceCommitMergeCommand} {
		c, ok := seen.Load().Lookup(name)
		if !ok || c.Class != control.ClassChange || c.Scope != control.ScopeDeploy {
			t.Fatalf("%s = %+v, %v", name, c, ok)
		}
	}
	p.as(0)
	if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); err != nil {
		t.Fatal("a refused call changed the merge")
	}
}
