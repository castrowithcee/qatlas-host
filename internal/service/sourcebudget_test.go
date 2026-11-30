package service_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// escapeHeavyPaths returns n file names below web/ of about 1000 characters that JSON writes as six bytes each.
func escapeHeavyPaths(tag string, n int) map[string]string {
	dirs := strings.Repeat(strings.Repeat("<", 200)+"/", 4)
	files := make(map[string]string, n)
	for i := range n {
		files[fmt.Sprintf("web/%s%s%s%03d", dirs, tag, strings.Repeat("<", 190), i)] = "x\n"
	}
	return files
}

func underFrameLimit(t *testing.T, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil || len(b) >= control.MaxResponseBytes {
		t.Fatalf("encoded answer is %d bytes, %v", len(b), err)
	}
}

func TestDiffAndShowOfEscapeHeavyTextStayInsideTheFrame(t *testing.T) {
	h, dir := changesHarness(t)
	body := strings.Repeat("<<<<<<<<<<<<<<<\n", gitrepo.MaxDiffBytes/16)
	writeTree(t, dir, map[string]string{"web/notes.txt": body})
	diff, err := h.diff(dir, "web/notes.txt")
	if err != nil || !diff.Truncated || !strings.Contains(diff.Diff, "+<<<") {
		t.Fatalf("diff = truncated %v, %d bytes, %v", diff.Truncated, len(diff.Diff), err)
	}
	underFrameLimit(t, diff)

	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "heavy")
	show, err := h.sourceShow(dir, headOf(t, dir))
	if err != nil || !show.Truncated || !strings.Contains(show.Diff, "+<<<") {
		t.Fatalf("show = truncated %v, %d bytes, %v", show.Truncated, len(show.Diff), err)
	}
	underFrameLimit(t, show)
}

func TestChangesWithEscapeHeavyPathsStayInsideTheFrame(t *testing.T) {
	h, dir := changesHarness(t)
	writeTree(t, dir, escapeHeavyPaths("c", 200))
	res, err := h.changes(dir)
	if err != nil || !res.Truncated || len(res.Changes) == 0 {
		t.Fatalf("changes = %d, truncated %v, %v", len(res.Changes), res.Truncated, err)
	}
	underFrameLimit(t, res)
}

func TestLogWithEscapeHeavyPathsStaysInsideTheFrame(t *testing.T) {
	h, dir := changesHarness(t)
	for _, tag := range []string{"a", "b", "c"} {
		writeTree(t, dir, escapeHeavyPaths(tag, 40))
		gitIn(t, dir, "add", "-A")
		gitIn(t, dir, "commit", "-q", "-m", "heavy "+tag)
	}
	res, err := h.sourceLog(dir, 3)
	if err != nil || !res.Truncated || len(res.Commits) == 0 || len(res.Commits) == 3 {
		t.Fatalf("log = %d commits, truncated %v, %v", len(res.Commits), res.Truncated, err)
	}
	underFrameLimit(t, res)

	// one commit larger than the budget on its own keeps a cut list of paths
	writeTree(t, dir, escapeHeavyPaths("d", gitrepo.MaxLogPaths))
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "huge")
	res, err = h.sourceLog(dir, 1)
	if err != nil || len(res.Commits) != 1 || !res.Commits[0].PathsTruncated || len(res.Commits[0].Paths) == 0 {
		t.Fatalf("log = %+v, %v", res, err)
	}
	underFrameLimit(t, res)
}
