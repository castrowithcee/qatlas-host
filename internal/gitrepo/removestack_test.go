package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const webSettings = ".qatlas/qhost/web.yaml"

func TestRemoveStackCommitDeletesOnlyTheStackAndItsSettings(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	f.commit(map[string]string{"web/.env": "A=1\n", "web2/compose.yaml": "b\n", webSettings: "version: 2\n", ".qatlas/qhost/db.yaml": "version: 2\n"})
	r, _ := cloneFixture(t, f)
	head, _ := r.Head(ctx)
	if in, set, err := r.HoldsStack(ctx, head, "web", webSettings); err != nil || !in || !set {
		t.Fatalf("holds = %v, %v, %v", in, set, err)
	}

	c, err := r.RemoveStackCommit(ctx, "web", webSettings, "qhost: remove stack web")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "diff", "--name-status", head, c); got != "D\t.qatlas/qhost/web.yaml\nD\tweb/.env\nD\tweb/compose.yaml" {
		t.Fatalf("commit = %q", got)
	}
	if now, _ := r.Head(ctx); now != head {
		t.Fatal("the commit moved HEAD")
	}
	if in, set, err := r.HoldsStack(ctx, c, "web", webSettings); err != nil || in || set {
		t.Fatalf("holds after = %v, %v, %v", in, set, err)
	}
	if err := r.Push(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RemoveStackCommit(ctx, "web", webSettings, "again"); !errors.Is(err, ErrUnchanged) {
		t.Fatalf("second commit: %v", err)
	}
}

// The working copy follows although the stack has a staged change, an edit and files that are gone already, and the
// staged change of another stack stays staged.
func TestWorkingCopyFollowsTheRemovalOfAStackWithLocalChanges(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	f.commit(map[string]string{"web/.env": "A=1\n", webSettings: "version: 2\n"})
	r, _ := cloneFixture(t, f)
	writeTree(t, r.dir, map[string]string{"web/.env": "A=2\n", "web/compose.yaml": "edited\n", webSettings: "edited\n", "db/compose.yaml": "other\n"})
	fixtureGit(t, r.dir, "add", "web/.env", "db/compose.yaml")

	c, err := r.RemoveStackCommit(ctx, "web", webSettings, "qhost: remove stack web")
	if err == nil {
		err = r.Push(ctx, c)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.RemoveAll(filepath.Join(r.dir, "web")), os.Remove(filepath.Join(r.dir, webSettings))); err != nil {
		t.Fatal(err)
	}
	if err := r.UnstageStack(ctx, "web", webSettings); err != nil {
		t.Fatal(err)
	}
	if err := r.FastForward(ctx, c); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "status", "--porcelain"); got != "M  db/compose.yaml" {
		t.Fatalf("status = %q", got)
	}
}

func TestRemoveStackCommitOfARootStackKeepsTheOtherSettings(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	localCommit(t, r.dir, map[string]string{"compose.yaml": "a\n", ".gitignore": "data/\n", webSettings: "version: 2\n", ".qatlas/qhost/old.yaml": "version: 2\n"})
	c, err := r.RemoveStackCommit(ctx, RootStack, webSettings, "qhost: remove stack web")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "ls-tree", "-r", "--name-only", c); got != ".qatlas/qhost/old.yaml" {
		t.Fatalf("left = %q", got)
	}
}

func TestRemoveStackCommitRefusesOtherPaths(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	for _, c := range [][2]string{{"web/data", webSettings}, {"..", webSettings}, {".git", webSettings}, {".qatlas", webSettings},
		{"web", "db/compose.yaml"}, {"web", ".qatlas/../db/compose.yaml"}, {"web", ".qatlas/qhost/*"}} {
		if _, err := r.RemoveStackCommit(ctx, c[0], c[1], "x"); err == nil {
			t.Errorf("%v accepted", c)
		}
		if err := r.UnstageStack(ctx, c[0], c[1]); err == nil {
			t.Errorf("%v unstaged", c)
		}
	}
}
