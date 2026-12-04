package gitrepo

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// gitFails runs git in the clean test environment and requires it to exit non-zero, as a conflicting merge does.
func gitFails(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Demo", "GIT_AUTHOR_EMAIL=demo@example.test", "GIT_COMMITTER_NAME=Demo", "GIT_COMMITTER_EMAIL=demo@example.test",
		"GIT_EDITOR=true"}
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git %v succeeded: %s", args, out)
	}
}

// conflictFixture has main and side changing web/.env differently, plus an ignored file and folder that no
// abort may touch. HEAD is main with its own change.
func conflictFixture(t *testing.T) *Repo {
	t.Helper()
	r := localFixture(t)
	localCommit(t, r.dir, map[string]string{".gitignore": "secrets.env\ndata/\n"})
	fixtureGit(t, r.dir, "checkout", "-q", "-b", "side")
	localCommit(t, r.dir, map[string]string{"web/.env": "APP_VERSION=side\n"})
	fixtureGit(t, r.dir, "checkout", "-q", "main")
	localCommit(t, r.dir, map[string]string{"web/.env": "APP_VERSION=main\n"})
	writeTree(t, r.dir, map[string]string{"secrets.env": "TOKEN=example\n", "data/db.bin": "rows\n"})
	return r
}

type conflictCase struct {
	name, op string
	open     func(t *testing.T, r *Repo)
}

var conflictCases = []conflictCase{
	{"merge", OpMerge, func(t *testing.T, r *Repo) { gitFails(t, r.dir, "merge", "side") }},
	{"cherry-pick", OpCherryPick, func(t *testing.T, r *Repo) { gitFails(t, r.dir, "cherry-pick", "side") }},
	{"rebase", OpRebase, func(t *testing.T, r *Repo) { gitFails(t, r.dir, "rebase", "side") }},
	{"revert", OpRevert, func(t *testing.T, r *Repo) {
		// reverting main's change conflicts once a later commit touched the same line
		localCommit(t, r.dir, map[string]string{"web/.env": "APP_VERSION=later\n"})
		gitFails(t, r.dir, "revert", "HEAD~1")
	}},
	{"stash pop", OpNone, func(t *testing.T, r *Repo) {
		writeTree(t, r.dir, map[string]string{"web/.env": "APP_VERSION=stashed\n"})
		fixtureGit(t, r.dir, "stash", "push", "-q", "web/.env")
		localCommit(t, r.dir, map[string]string{"web/.env": "APP_VERSION=moved\n"})
		gitFails(t, r.dir, "stash", "pop")
	}},
}

func TestConflictDetectAndAbortPerOperation(t *testing.T) {
	ctx := context.Background()
	for _, tc := range conflictCases {
		t.Run(tc.name, func(t *testing.T) {
			r := conflictFixture(t)
			if c, err := r.Conflict(ctx); err != nil || c.Open() {
				t.Fatalf("clean: %+v, %v", c, err)
			}
			tc.open(t, r)
			want := Conflict{Operation: tc.op, Paths: []string{"web/.env"}}
			c, err := r.Conflict(ctx)
			if err != nil || c.Operation != want.Operation || !slices.Equal(c.Paths, want.Paths) {
				t.Fatalf("conflict = %+v, %v; want %+v", c, err, want)
			}
			stashes := fixtureGit(t, r.dir, "stash", "list")
			head := fixtureGit(t, r.dir, "rev-parse", "main") // a rebase detaches HEAD until it is aborted

			if err := r.AbortConflict(ctx, Conflict{Operation: OpMerge + "x", Paths: want.Paths}); !errors.Is(err, ErrConflictChanged) {
				t.Fatalf("wrong operation: %v", err)
			}
			if err := r.AbortConflict(ctx, Conflict{Operation: tc.op}); !errors.Is(err, ErrConflictChanged) {
				t.Fatalf("wrong paths: %v", err)
			}
			if err := r.AbortConflict(ctx, c); err != nil {
				t.Fatal(err)
			}
			if err := r.AbortConflict(ctx, c); !errors.Is(err, ErrNoConflict) {
				t.Fatalf("second abort: %v", err)
			}
			wantAborted(t, r, head, stashes)
		})
	}
}

// wantAborted checks the state an abort must leave: nothing open, HEAD and stash as before, a clean status,
// and the ignored files untouched.
func wantAborted(t *testing.T, r *Repo, head, stashes string) {
	t.Helper()
	if c, err := r.Conflict(context.Background()); err != nil || c.Open() {
		t.Fatalf("after abort: %+v, %v", c, err)
	}
	if got := fixtureGit(t, r.dir, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved: %s", got)
	}
	if got := fixtureGit(t, r.dir, "stash", "list"); got != stashes {
		t.Fatalf("stash list = %q, want %q", got, stashes)
	}
	wantClean(t, r)
	if got := readFile(t, filepath.Join(r.dir, "secrets.env")); got != "TOKEN=example\n" {
		t.Fatalf("secrets.env = %q", got)
	}
	if got := readFile(t, filepath.Join(r.dir, "data/db.bin")); got != "rows\n" {
		t.Fatalf("data/db.bin = %q", got)
	}
}

func TestAbortConflictRemovesAPathTheStashAdded(t *testing.T) {
	ctx := context.Background()
	r := conflictFixture(t)
	writeTree(t, r.dir, map[string]string{"web/added.txt": "stash\n"})
	fixtureGit(t, r.dir, "add", "web/added.txt")
	fixtureGit(t, r.dir, "stash", "push", "-q")
	localCommit(t, r.dir, map[string]string{"web/added.txt": "head\n"})
	gitFails(t, r.dir, "stash", "pop")
	c, err := r.Conflict(ctx)
	if err != nil || c.Operation != OpNone || !slices.Equal(c.Paths, []string{"web/added.txt"}) {
		t.Fatalf("conflict = %+v, %v", c, err)
	}
	if err := r.AbortConflict(ctx, c); err != nil {
		t.Fatal(err)
	}
	wantClean(t, r)
	if got := readFile(t, filepath.Join(r.dir, "web/added.txt")); got != "head\n" {
		t.Fatalf("added.txt = %q", got)
	}
}

func TestCommitPathsAndDiscardRefuseAnUnmergedPath(t *testing.T) {
	ctx := context.Background()
	r := conflictFixture(t)
	gitFails(t, r.dir, "merge", "side")
	head := fixtureGit(t, r.dir, "rev-parse", "HEAD")
	if _, err := r.CommitPaths(ctx, head, []string{"web/.env"}, nil, "m"); !errors.Is(err, ErrUnmerged) {
		t.Fatalf("commit: %v", err)
	}
	if err := r.Discard(ctx, []string{"web/.env"}); !errors.Is(err, ErrUnmerged) {
		t.Fatalf("discard: %v", err)
	}
}
