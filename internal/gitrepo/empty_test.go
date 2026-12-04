package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func emptyFolder(t *testing.T) string {
	t.Helper()
	if _, err := lookIn(fixedPath, "git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := filepath.Join(t.TempDir(), "stacks")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInitEmptyStartsARepositoryOverAnEmptyTree(t *testing.T) {
	ctx := context.Background()
	dir := emptyFolder(t)

	id, err := InitEmpty(ctx, Config{Local: true}, dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != ".git" {
		t.Fatalf("entries = %v, err %v", entries, err)
	}
	if got := fixtureGit(t, dir, "rev-parse", "HEAD"); got != id {
		t.Fatalf("HEAD = %s, InitEmpty returned %s", got, id)
	}
	if got := fixtureGit(t, dir, "symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Fatalf("branch = %q", got)
	}
	if got := fixtureGit(t, dir, "ls-tree", "-r", "--name-only", "HEAD"); got != "" {
		t.Fatalf("tree = %q", got)
	}
	if got := fixtureGit(t, dir, "remote"); got != "" {
		t.Fatalf("remotes = %q", got)
	}
	if got := fixtureGit(t, dir, "show", "-s", "--format=%an|%ae|%cn|%ce|%s|%P", id); got !=
		commitName+"|"+commitEmail+"|"+commitName+"|"+commitEmail+"|"+emptyCommitMessage+"|" {
		t.Fatalf("commit = %q", got)
	}
	if _, err := InitEmpty(ctx, Config{Local: true}, dir); !errors.Is(err, ErrHasGit) {
		t.Fatalf("second start: %v", err)
	}
}

// wantResetRefusedOverAFile checks that a file the remote would overwrite stops the move and is removed afterwards.
func wantResetRefusedOverAFile(t *testing.T, r *Repo, dir, remoteHead, head string) {
	t.Helper()
	ctx := context.Background()
	// A file of the folder that the remote would overwrite stops the move and moves nothing.
	writeTree(t, dir, map[string]string{"README.md": "mine\n"})
	if err := r.ResetBranch(ctx, remoteHead); err == nil {
		t.Fatal("overwrote an untracked file")
	}
	if got := fixtureGit(t, dir, "rev-parse", "main"); got != head {
		t.Fatalf("a refused move left the branch at %s", got)
	}
	if got := readFile(t, filepath.Join(dir, "README.md")); got != "mine\n" {
		t.Fatalf("README.md = %q", got)
	}
	if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyHostFollowsTheRemoteAndKeepsItsFiles(t *testing.T) {
	ctx := context.Background()
	remote := newRemote(t)
	remoteHead := fixtureGit(t, remote.work, "rev-parse", "HEAD")
	dir := emptyFolder(t)
	head, err := InitEmpty(ctx, Config{Local: true}, dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(testConfig(t), dir)
	if err != nil {
		t.Fatal(err)
	}

	// The remote has files and the host has none: the host follows, it does not differ.
	cmp, err := r.CompareRemote(ctx, remote.bare)
	if err != nil {
		t.Fatal(err)
	}
	if cmp.State != RemoteEqual || cmp.Commit != remoteHead || cmp.PathCount != 0 || cmp.Scan.Total != 0 {
		t.Fatalf("comparison = %+v", cmp)
	}
	if err := r.AddRemote(ctx, remote.bare); err != nil {
		t.Fatal(err)
	}
	if err := r.FetchBranch(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLocalHistory(ctx, head); err != nil {
		t.Fatal(err)
	}

	wantResetRefusedOverAFile(t, r, dir, remoteHead, head)

	if err := r.ResetBranch(ctx, remoteHead); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, dir, "rev-parse", "main", LocalHistoryRef); got != remoteHead+"\n"+head {
		t.Fatalf("refs = %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "web", "compose.yaml")); got != "a\n" {
		t.Fatalf("web/compose.yaml = %q", got)
	}
	wantClean(t, r)
	if got := fixtureGit(t, remote.bare, "rev-parse", "main"); got != remoteHead {
		t.Fatalf("remote main = %s", got)
	}
}

func TestAHostWithFilesStillDiffersFromTheRemote(t *testing.T) {
	ctx := context.Background()
	remote := newRemote(t)
	r := hostRepo(t, map[string]string{"other.txt": "o\n"})
	cmp, err := r.CompareRemote(ctx, remote.bare)
	if err != nil || cmp.State != RemoteDifferent {
		t.Fatalf("comparison = %+v, err %v", cmp, err)
	}
}
