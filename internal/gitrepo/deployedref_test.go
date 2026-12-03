package gitrepo

import (
	"context"
	"slices"
	"testing"
)

func TestSetDeployedRefSurvivesGcAndForcePush(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	deployed, _ := r.Head(ctx)
	if err := r.SetDeployedRef(ctx, "web", deployed); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "rev-parse", DeployedRefPrefix+"web"); got != deployed {
		t.Fatalf("ref = %s, want %s", got, deployed)
	}

	// Force-push a history without the deployed commit, take it over and drop everything that kept the old one.
	fixtureGit(t, f.work, "checkout", "-q", "--orphan", "other")
	next := f.commit(map[string]string{"web/compose.yaml": "z\n"})
	fixtureGit(t, f.work, "push", "-q", f.bare, "+other:main")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, r.dir, "update-ref", "refs/heads/main", "refs/remotes/origin/main")
	fixtureGit(t, r.dir, "reflog", "expire", "--expire=now", "--all")
	fixtureGit(t, r.dir, "gc", "-q", "--prune=now")

	got, err := r.ChangedFolders(ctx, deployed, next)
	if err != nil || !slices.Contains(got, "web") {
		t.Fatalf("ChangedFolders = %v, %v", got, err)
	}

	// Without the ref the same diff fails: the commit is gone.
	fixtureGit(t, r.dir, "update-ref", "-d", DeployedRefPrefix+"web")
	fixtureGit(t, r.dir, "gc", "-q", "--prune=now")
	if _, err := r.ChangedFolders(ctx, deployed, next); err == nil {
		t.Fatal("diff worked without the ref")
	}
}

func TestSetDeployedRefMovesAndIsNeverPushed(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	first, _ := r.Head(ctx)
	next := f.commit(map[string]string{"web/compose.yaml": "b\n"})
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{first, next} {
		if err := r.SetDeployedRef(ctx, "web", c); err != nil {
			t.Fatal(err)
		}
	}
	if got := fixtureGit(t, r.dir, "rev-parse", DeployedRefPrefix+"web"); got != next {
		t.Fatalf("ref = %s, want %s", got, next)
	}
	if err := r.TagCommit(ctx, RunTag("web01", "web", idNew), next); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, f.bare, "for-each-ref", "refs/qhost"); got != "" {
		t.Fatalf("remote has refs: %q", got)
	}
}

func TestSetDeployedRefRejectsBadInput(t *testing.T) {
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	head, _ := r.Head(ctx)
	for _, stack := range []string{"", "a..b", "a b", "x.lock", "a/"} {
		if err := r.SetDeployedRef(ctx, stack, head); err == nil {
			t.Errorf("stack %q accepted", stack)
		}
	}
	if err := r.SetDeployedRef(ctx, "web", "abc"); err == nil {
		t.Error("short commit accepted")
	}
}
