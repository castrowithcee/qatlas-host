package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeRemoteMergesPushesAndKeepsUncommittedChanges(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	writeTree(t, r.dir, map[string]string{"web/.env": "VERSION=2\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "local deploy commit")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"db/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	writeTree(t, r.dir, map[string]string{"README.md": "edited, not committed\n"})

	commit, err := r.MergeRemote(ctx, local, remote)
	if err != nil {
		t.Fatalf("MergeRemote = %q, %v", commit, err)
	}
	if got := fixtureGit(t, r.dir, "rev-list", "--parents", "-n1", commit); got != commit+" "+local+" "+remote {
		t.Fatalf("parents = %q, want head then remote", got)
	}
	if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != commit {
		t.Fatalf("remote main = %s, want the merge commit", got)
	}
	if h, _ := r.Head(ctx); h != commit {
		t.Fatalf("HEAD = %s, want the merge commit", h)
	}
	if got := fixtureGit(t, r.dir, "show", commit+":web/.env"); got != "VERSION=2" {
		t.Fatalf("local file = %q", got)
	}
	if got := fixtureGit(t, r.dir, "show", commit+":db/compose.yaml"); got != "b" {
		t.Fatalf("remote file = %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "README.md")); string(b) != "edited, not committed\n" {
		t.Fatalf("the uncommitted change was lost: %q", b)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "db", "compose.yaml")); err != nil {
		t.Fatal("the working copy did not follow the merge")
	}
}

func TestMergeRemoteRefusesAConflictAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	writeTree(t, r.dir, map[string]string{"web/compose.yaml": "local\n"})
	fixtureGit(t, r.dir, "commit", "-q", "-a", "-m", "local")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"web/compose.yaml": "remote\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := r.MergeRemote(ctx, local, remote)
	var conflict *MergeConflictError
	if !errors.As(err, &conflict) || len(conflict.Files) != 1 || conflict.Files[0] != "web/compose.yaml" || conflict.More {
		t.Fatalf("MergeRemote = %v, %+v", err, conflict)
	}
	if h, _ := r.Head(ctx); h != local {
		t.Fatal("a conflict moved the branch")
	}
	if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != remote {
		t.Fatal("a conflict pushed")
	}
	if got := fixtureGit(t, r.dir, "status", "--porcelain"); got != "" {
		t.Fatalf("the working copy changed: %q", got)
	}
}

func TestMergeRemoteRefusesASecretInALocalCommitWithoutPushing(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	value := strings.ReplaceAll(t.Name()+t.TempDir(), "/", "")
	writeTree(t, r.dir, map[string]string{"web/.env": "DEMO_PASSWORD=" + value + "\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "local")
	// The file is in an older local commit, a parent of the merge.
	writeTree(t, r.dir, map[string]string{"web/more.txt": "x\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "local 2")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"db/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := r.MergeRemote(ctx, local, remote)
	var secrets *SecretsError
	if !errors.As(err, &secrets) || secrets.Scan.Total < 1 || secrets.Scan.Findings[0].Path != "web/.env" || strings.Contains(err.Error(), value) {
		t.Fatalf("MergeRemote = %v", err)
	}
	if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != remote {
		t.Fatal("a secret was pushed")
	}
	if h, _ := r.Head(ctx); h != local {
		t.Fatal("a refused merge moved the branch")
	}
}

func TestMergeRemoteNeedsGit238(t *testing.T) {
	ctx := context.Background()
	for version, old := range map[string]bool{"git version 2.37.9": true, "git version 1.9.0": true, "git version 2.38.0": false,
		"git version 2.39.2 (Apple Git-143)": false, "git version 3.0.1": false, "nonsense": true} {
		testGitVersion = version
		t.Cleanup(func() { testGitVersion = "" })
		r := &Repo{}
		if err := r.checkMergeTree(ctx); errors.Is(err, ErrGitTooOld) != old || (err != nil && !old) {
			t.Fatalf("%q: %v", version, err)
		}
	}
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	testGitVersion = "git version 2.30.2"
	fixtureGit(t, r.dir, "commit", "-q", "--allow-empty", "-m", "local")
	local, _ := r.Head(ctx)
	remote := f.commit(map[string]string{"db/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := r.MergeRemote(ctx, local, remote)
	if !errors.Is(err, ErrGitTooOld) || !strings.Contains(err.Error(), "source follow-remote") {
		t.Fatalf("MergeRemote = %v", err)
	}
}

func TestMergeRemoteRefusesMovedBindingsAnOpenOperationAndNothingToMerge(t *testing.T) {
	ctx := context.Background()
	r, local, remote := divergedFixture(t)
	if _, err := r.MergeRemote(ctx, remote, remote); !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("wrong head: %v", err)
	}
	if _, err := r.MergeRemote(ctx, local, local); !errors.Is(err, ErrRemoteMoved) {
		t.Fatalf("wrong remote: %v", err)
	}
	p := filepath.Join(r.dir, ".git", "MERGE_HEAD")
	if err := os.WriteFile(p, []byte(remote+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.MergeRemote(ctx, local, remote); !errors.Is(err, ErrOperationOpen) {
		t.Fatalf("open merge: %v", err)
	}
	os.Remove(p)

	// a branch that holds the remote already, and one the remote holds
	fixtureGit(t, r.dir, "merge", "-q", "--no-edit", remote)
	merged, _ := r.Head(ctx)
	if _, err := r.MergeRemote(ctx, merged, remote); !errors.Is(err, ErrNothingToMerge) {
		t.Fatalf("nothing to merge: %v", err)
	}
	fixtureGit(t, r.dir, "reset", "-q", "--hard", remote)
	if _, err := r.MergeRemote(ctx, remote, remote); !errors.Is(err, ErrNothingToFollow) {
		t.Fatalf("nothing to follow: %v", err)
	}
}
