package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// divergedFixture is a clone with one local commit (a stand-in for a deploy commit) and a remote that moved on.
func divergedFixture(t *testing.T) (r *Repo, local, remote string) {
	t.Helper()
	ctx := context.Background()
	f := newRemote(t)
	r, _ = cloneFixture(t, f)
	writeTree(t, r.dir, map[string]string{"web/.env": "VERSION=2\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "local deploy commit")
	local, _ = r.Head(ctx)
	remote = f.commit(map[string]string{"db/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	return r, local, remote
}

func TestFollowRemoteKeepsLocalCommitsUnderARef(t *testing.T) {
	ctx := context.Background()
	r, local, remote := divergedFixture(t)
	writeTree(t, r.dir, map[string]string{"README.md": "edited, not committed\n", "new.txt": "n\n"})

	commits, truncated, err := r.LocalCommits(ctx, remote, 10)
	if err != nil || truncated || len(commits) != 1 || commits[0].ID != local || commits[0].Subject != "local deploy commit" {
		t.Fatalf("LocalCommits = %+v, %v, %v", commits, truncated, err)
	}
	ref, err := r.FollowRemote(ctx, local, remote)
	if err != nil || !strings.HasPrefix(ref, KeptRefPrefix) {
		t.Fatalf("FollowRemote = %q, %v", ref, err)
	}
	if h, _ := r.Head(ctx); h != remote {
		t.Fatalf("HEAD = %s, want the remote commit", h)
	}
	if got := fixtureGit(t, r.dir, "rev-parse", ref); got != local {
		t.Fatalf("%s = %s, want the local commit", ref, got)
	}
	// the local deploy commit and its files stay reachable through the ref
	if got := fixtureGit(t, r.dir, "cat-file", "-t", local); got != "commit" {
		t.Fatalf("local commit: %s", got)
	}
	if got := fixtureGit(t, r.dir, "show", ref+":web/.env"); got != "VERSION=2" {
		t.Fatalf("kept file = %q", got)
	}
	wantUncommittedKept(t, r, ref, local)
}

func wantUncommittedKept(t *testing.T, r *Repo, ref, local string) {
	t.Helper()
	ctx := context.Background()
	if b, _ := os.ReadFile(filepath.Join(r.dir, "README.md")); string(b) != "edited, not committed\n" {
		t.Fatalf("the uncommitted change was lost: %q", b)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "new.txt")); err != nil {
		t.Fatal(err)
	}
	// the branch follows the remote now: nothing is left to follow
	remote, _ := r.Head(ctx)
	if _, err := r.FollowRemote(ctx, remote, remote); !errors.Is(err, ErrNothingToFollow) {
		t.Fatalf("second follow of a followed branch: %v", err)
	}
	refs, err := r.KeptRefs(ctx)
	if err != nil || len(refs) != 1 || refs[0].Ref != ref || refs[0].Commit != local || refs[0].Subject != "local deploy commit" || refs[0].Date.IsZero() {
		t.Fatalf("KeptRefs = %+v, %v", refs, err)
	}
}

func TestFollowRemoteRefusesWhenAnUncommittedChangeWouldBeOverwritten(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	fixtureGit(t, r.dir, "commit", "-q", "--allow-empty", "-m", "local")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"web/compose.yaml": "remote\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	writeTree(t, r.dir, map[string]string{"web/compose.yaml": "mine\n"})
	if _, err := r.FollowRemote(ctx, local, remote); !errors.Is(err, ErrResetRefused) {
		t.Fatalf("FollowRemote = %v", err)
	}
	if h, _ := r.Head(ctx); h != local {
		t.Fatal("a refused follow moved the branch")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "web/compose.yaml")); string(b) != "mine\n" {
		t.Fatalf("the change was lost: %q", b)
	}
	if refs, _ := r.KeptRefs(ctx); len(refs) != 0 {
		t.Fatalf("a refused follow left refs: %+v", refs)
	}
}

func TestFollowRemoteRefusesAnOpenOperationAndMovedBindings(t *testing.T) {
	ctx := context.Background()
	r, local, remote := divergedFixture(t)
	if _, err := r.FollowRemote(ctx, remote, remote); !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("wrong head: %v", err)
	}
	if _, err := r.FollowRemote(ctx, local, local); !errors.Is(err, ErrRemoteMoved) {
		t.Fatalf("wrong remote: %v", err)
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD", "REVERT_HEAD"} {
		p := filepath.Join(r.dir, ".git", name)
		if err := os.WriteFile(p, []byte(remote+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := r.FollowRemote(ctx, local, remote); !errors.Is(err, ErrOperationOpen) {
			t.Fatalf("%s open: %v", name, err)
		}
		os.Remove(p)
	}
	if err := os.Mkdir(filepath.Join(r.dir, ".git", "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := r.FollowRemote(ctx, local, remote); !errors.Is(err, ErrOperationOpen) {
		t.Fatalf("rebase open: %v", err)
	}
	if h, _ := r.Head(ctx); h != local {
		t.Fatal("a refused follow moved the branch")
	}
}

func TestUndoFollowRestoresTheKeptCommitWhileOnTheRemote(t *testing.T) {
	ctx := context.Background()
	r, local, remote := divergedFixture(t)
	ref, err := r.FollowRemote(ctx, local, remote)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UndoFollow(ctx, "refs/heads/main", remote); !errors.Is(err, ErrNoSuchKept) {
		t.Fatalf("a ref that is no kept ref: %v", err)
	}
	if err := r.UndoFollow(ctx, ref, local); !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("wrong head: %v", err)
	}
	if err := r.UndoFollow(ctx, ref, remote); err != nil {
		t.Fatal(err)
	}
	if h, _ := r.Head(ctx); h != local {
		t.Fatalf("HEAD = %s, want the kept commit", h)
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "web/.env")); string(b) != "VERSION=2\n" {
		t.Fatalf("working copy after undo: %q", b)
	}
	if refs, _ := r.KeptRefs(ctx); len(refs) != 1 {
		t.Fatalf("the ref is kept after the undo: %+v", refs)
	}
	if err := r.UndoFollow(ctx, ref, local); !errors.Is(err, ErrNotOnRemote) {
		t.Fatalf("undo off the remote commit: %v", err)
	}
}

func TestUndoFollowRefusesOnceTheBranchMovedOnFromTheRemoteCommit(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	fixtureGit(t, r.dir, "commit", "-q", "--allow-empty", "-m", "local")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"db/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	ref, err := r.FollowRemote(ctx, local, remote)
	if err != nil {
		t.Fatal(err)
	}
	// a commit of the branch that is not the remote commit
	fixtureGit(t, r.dir, "commit", "-q", "--allow-empty", "-m", "after")
	after, _ := r.Head(ctx)
	if err := r.UndoFollow(ctx, ref, after); !errors.Is(err, ErrNotOnRemote) {
		t.Fatalf("UndoFollow = %v", err)
	}
	if h, _ := r.Head(ctx); h != after {
		t.Fatal("a refused undo moved the branch")
	}
}

func TestEachFollowGetsARefOfItsOwn(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	var refs, locals []string
	for range 3 {
		fixtureGit(t, r.dir, "commit", "-q", "--allow-empty", "-m", "local")
		local, _ := r.Head(ctx)
		remote := f.commit(map[string]string{"db/compose.yaml": strings.Repeat("x", len(refs)+2) + "\n"})
		if err := r.Fetch(ctx); err != nil {
			t.Fatal(err)
		}
		ref, err := r.FollowRemote(ctx, local, remote)
		if err != nil {
			t.Fatal(err)
		}
		refs, locals = append(refs, ref), append(locals, local)
	}
	seen := map[string]bool{}
	for i, ref := range refs {
		if seen[ref] {
			t.Fatalf("ref %s used twice", ref)
		}
		seen[ref] = true
		if got := fixtureGit(t, r.dir, "rev-parse", ref); got != locals[i] {
			t.Fatalf("%s = %s, want %s", ref, got, locals[i])
		}
	}
	listed, err := r.KeptRefs(ctx)
	if err != nil || len(listed) != 3 {
		t.Fatalf("KeptRefs = %+v, %v", listed, err)
	}
	if listed[0].Ref != refs[2] {
		t.Fatalf("not newest first: %+v, made %v", listed, refs)
	}
}
