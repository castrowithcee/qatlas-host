package service_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// wantEmptySourceShown checks that an empty source is listed, polled and shown like any other.
func wantEmptySourceShown(t *testing.T, h *harness, dir string, res control.SourceAddResult) {
	t.Helper()
	list := h.sourceList()
	if len(list.Sources) != 1 || list.Sources[0].Kind != control.SourceKindLocal || list.Sources[0].Path != dir {
		t.Fatalf("list = %+v", list)
	}
	st := h.waitStatus("empty source polled", func(st control.StatusResult) bool {
		return len(st.Engine.Sources) == 1 && st.Engine.Sources[0].Head == res.Head
	})
	if src := st.Engine.Sources[0]; src.Kind != control.SourceKindLocal || src.PollError != "" || len(st.Engine.Stacks) != 0 {
		t.Fatalf("status = %+v, stacks %+v", src, st.Engine.Stacks)
	}
	var stacks control.StacksResult
	if err := h.call(control.StacksListCommand, nil, &stacks); err != nil || len(stacks.Stacks) != 0 {
		t.Fatalf("stacks = %+v, err %v", stacks, err)
	}
}

func TestSourceAddOfAnEmptyFolderBindsAnEmptyLocalSource(t *testing.T) {
	h := realGitService(t)
	dir := newFolder(t)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := h.sourceAdd(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != dir || res.Kind != control.SourceKindLocal || res.Head != headOf(t, dir) || res.Files != 0 {
		t.Fatalf("add = %+v", res)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != ".git" {
		t.Fatalf("entries = %v, err %v", entries, err)
	}
	if got := gitOut(t, dir, "ls-tree", "-r", "--name-only", "HEAD"); got != "" {
		t.Fatalf("first commit holds %q", got)
	}
	if got := gitOut(t, dir, "remote"); got != "" {
		t.Fatalf("remotes = %q", got)
	}

	wantEmptySourceShown(t, h, dir, res)
}

func TestSourceAddOfAMissingFolderCreatesNothingAndAnAddressStaysAClone(t *testing.T) {
	h := realGitService(t)
	missing := filepath.Join(newFolder(t), "new")

	if res := h.inspect(missing, ""); res.Case != control.SourceCaseEmpty {
		t.Fatalf("inspect = %+v", res)
	}
	// The client creates the folder; the service never does.
	_, err := h.sourceAdd(missing)
	wantCode(t, err, control.CodeInvalid)
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("the service created the folder: %v", err)
	}

	empty := newFolder(t)
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	err = h.call(control.SourceAddCommand, control.SourceAddArgs{Path: empty, URL: originURL}, &control.SourceAddResult{})
	wantCode(t, err, control.CodeInvalid)
	if _, err := os.Lstat(filepath.Join(empty, ".git")); !os.IsNotExist(err) {
		t.Fatalf("a refused add started a repository: %v", err)
	}
	if got := h.sourceList().Sources; len(got) != 0 {
		t.Fatalf("sources = %+v", got)
	}
}
