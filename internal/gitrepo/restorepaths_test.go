package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestRestorePathsCommitsTheEarlierStateAndLeavesTheFolderAlone(t *testing.T) {
	isolateTempDir(t, "qhost-commit-*")
	ctx := context.Background()
	f := newRemote(t)
	f.commit(map[string]string{"web/.env": "V=1\n"})
	r, _ := cloneFixture(t, f)
	before, _ := r.Head(ctx)
	writeTree(t, r.dir, map[string]string{"web/.env": "V=2\n", "web/new.txt": "new\n", "web/compose.yaml": "changed\n"})
	if _, err := r.CommitPaths(ctx, before, []string{"web/.env", "web/new.txt", "web/compose.yaml"}, nil, "change"); err != nil {
		t.Fatal(err)
	}
	// By hand: a change, a file that is not in the earlier commit and one that is gone.
	writeTree(t, r.dir, map[string]string{"web/.env": "V=1\nHAND=1\n", "web/new.txt": "by hand\n"})
	if err := os.Remove(filepath.Join(r.dir, "web", "compose.yaml")); err != nil {
		t.Fatal(err)
	}

	paths := []string{"web/new.txt", "web/.env", "web/compose.yaml"}
	id, err := r.RestorePaths(ctx, before, paths, nil, "restore")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "diff", "--name-status", before, id); got != "" {
		t.Fatalf("the commit differs from the earlier state: %q", got)
	}
	if h, _ := r.Head(ctx); h != id || fixtureGit(t, f.bare, "rev-parse", "main") != id {
		t.Fatalf("head %s, want %s here and on the remote", h, id)
	}
	if got := fixtureGit(t, r.dir, "status", "--porcelain", "--untracked-files=all"); got != "M web/.env\n D web/compose.yaml\n?? web/new.txt" {
		t.Fatalf("status = %q", got)
	}
	if readFile(t, filepath.Join(r.dir, "web/.env")) != "V=1\nHAND=1\n" || readFile(t, filepath.Join(r.dir, "web/new.txt")) != "by hand\n" {
		t.Fatal("a file of the folder changed")
	}
	if _, err := r.RestorePaths(ctx, before, paths, nil, "again"); !errors.Is(err, ErrUnchanged) {
		t.Fatalf("a second time: %v", err)
	}
}

func TestRestorePathsRefusals(t *testing.T) {
	ctx := context.Background()
	r, _ := cloneFixture(t, newRemote(t))
	head, _ := r.Head(ctx)
	if _, err := r.RestorePaths(ctx, strings.Repeat("0", 40), []string{"web/compose.yaml"}, nil, "m"); !errors.Is(err, ErrNoCommit) {
		t.Errorf("a commit that is not there: %v", err)
	}
	list := []stacks.Stack{{Name: "web", Folder: "web"}}
	if _, err := r.RestorePaths(ctx, head, []string{"web/secrets.env"}, list, "m"); !errors.Is(err, ErrExcluded) {
		t.Errorf("a file of the host: %v", err)
	}
	for _, p := range [][]string{nil, {"../x"}, {"web/.git/config"}, {"web"}} {
		if _, err := r.RestorePaths(ctx, head, p, nil, "m"); err == nil || errors.Is(err, ErrUnchanged) {
			t.Errorf("%v: %v", p, err)
		}
	}
	if h, _ := r.Head(ctx); h != head {
		t.Error("a refusal moved the branch")
	}
}
