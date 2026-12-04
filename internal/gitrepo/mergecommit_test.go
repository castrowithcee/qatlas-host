package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// openTwoFileMerge commits a base, a side branch and a main change that conflict in web/a.txt and web/b.txt,
// leaves the ignored host files in place and starts the merge of side into main. It returns HEAD and MERGE_HEAD.
func openTwoFileMerge(t *testing.T, dir string, sideExtra map[string]string) (head, mergeHead string) {
	t.Helper()
	localCommit(t, dir, map[string]string{".gitignore": "secrets.env\ndata/\n", "web/a.txt": "base\n", "web/b.txt": "base\n"})
	fixtureGit(t, dir, "checkout", "-q", "-b", "side")
	side := map[string]string{"web/a.txt": "side a\n", "web/b.txt": "side b\n"}
	for k, v := range sideExtra {
		side[k] = v
	}
	mergeHead = localCommit(t, dir, side)
	fixtureGit(t, dir, "checkout", "-q", "main")
	head = localCommit(t, dir, map[string]string{"web/a.txt": "main a\n", "web/b.txt": "main b\n"})
	writeTree(t, dir, map[string]string{"secrets.env": "TOKEN=example\n", "data/db.bin": "rows\n"})
	gitFails(t, dir, "merge", "side")
	return head, mergeHead
}

func wantHostFilesUntouched(t *testing.T, r *Repo) {
	t.Helper()
	if got := readFile(t, filepath.Join(r.dir, "secrets.env")); got != "TOKEN=example\n" {
		t.Fatalf("secrets.env = %q", got)
	}
	if got := readFile(t, filepath.Join(r.dir, "data/db.bin")); got != "rows\n" {
		t.Fatalf("data/db.bin = %q", got)
	}
}

func wantMergeConflict(t *testing.T, r *Repo, paths ...string) {
	t.Helper()
	if c, err := r.Conflict(context.Background()); err != nil || c.Operation != OpMerge || !slices.Equal(c.Paths, paths) {
		t.Fatalf("conflict = %+v, %v; want %v", c, err, paths)
	}
}

// resolveMineAndWorking resolves web/a.txt with mine and web/b.txt with a hand-edited working file.
func resolveMineAndWorking(t *testing.T, r *Repo, head, mergeHead string) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.CommitMerge(ctx, head, mergeHead, "m"); !errors.Is(err, ErrUnmerged) {
		t.Fatalf("unresolved: %v", err)
	}
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", TakeMine); err != nil {
		t.Fatal(err)
	}
	wantMergeConflict(t, r, "web/b.txt")
	writeTree(t, r.dir, map[string]string{"web/b.txt": "edited by hand\n"})
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/b.txt", TakeWorking); err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/b.txt", TakeWorking); !errors.Is(err, ErrNotConflicted) {
		t.Fatalf("resolved path again: %v", err)
	}
}

// wantMergeDone checks that the merge ended: nothing open, no state file left, clean status.
func wantMergeDone(t *testing.T, r *Repo) {
	t.Helper()
	if c, err := r.Conflict(context.Background()); err != nil || c.Open() {
		t.Fatalf("still open: %+v, %v", c, err)
	}
	for _, name := range []string{"MERGE_HEAD", "MERGE_MSG", "MERGE_MODE"} {
		if _, err := os.Lstat(filepath.Join(r.dir, ".git", name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s is left: %v", name, err)
		}
	}
	wantClean(t, r)
}

func TestResolveTwoFilesAndCommitMergeWithPush(t *testing.T) {
	isolateTempDir(t, "qhost-commit-*")
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	head, mergeHead := openTwoFileMerge(t, r.dir, nil)
	wantMergeConflict(t, r, "web/a.txt", "web/b.txt")
	if got, err := r.MergeHead(ctx); err != nil || got != mergeHead {
		t.Fatalf("merge head = %s, %v", got, err)
	}
	resolveMineAndWorking(t, r, head, mergeHead)

	id, err := r.CommitMerge(ctx, head, mergeHead, "Merge side\n\x1b[31m")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "rev-list", "--parents", "-n1", id); got != id+" "+head+" "+mergeHead {
		t.Fatalf("parents = %q", got)
	}
	if got := fixtureGit(t, r.dir, "show", "-s", "--format=%an <%ae>|%B", id); got != "qhost <qhost@localhost.invalid>|Merge side [31m" {
		t.Fatalf("commit = %q", got)
	}
	if got := fixtureGit(t, r.dir, "show", id+":web/a.txt") + "|" + fixtureGit(t, r.dir, "show", id+":web/b.txt"); got != "main a|edited by hand" {
		t.Fatalf("content = %q", got)
	}
	if h, _ := r.Head(ctx); h != id {
		t.Fatalf("head = %s", h)
	}
	if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != id {
		t.Fatalf("remote main = %s", got)
	}
	wantMergeDone(t, r)
	wantHostFilesUntouched(t, r)
}

func TestResolveTheirsAndTheDeletedSides(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	// side deletes web/a.txt and edits web/b.txt, main edits web/a.txt and deletes web/b.txt, so the merge has
	// one path each that one side deleted (UD and DU) plus a plain content conflict in web/c.txt.
	localCommit(t, r.dir, map[string]string{"web/a.txt": "base\n", "web/b.txt": "base\n", "web/c.txt": "base\n"})
	fixtureGit(t, r.dir, "checkout", "-q", "-b", "side")
	fixtureGit(t, r.dir, "rm", "-q", "web/a.txt")
	writeTree(t, r.dir, map[string]string{"web/b.txt": "side b\n", "web/c.txt": "side c\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "side")
	mergeHead := fixtureGit(t, r.dir, "rev-parse", "HEAD")
	fixtureGit(t, r.dir, "checkout", "-q", "main")
	fixtureGit(t, r.dir, "rm", "-q", "web/b.txt")
	writeTree(t, r.dir, map[string]string{"web/a.txt": "main a\n", "web/c.txt": "main c\n"})
	fixtureGit(t, r.dir, "add", "-A")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "main")
	head := fixtureGit(t, r.dir, "rev-parse", "HEAD")
	gitFails(t, r.dir, "merge", "side")

	// web/a.txt: deleted by them, so theirs deletes it. web/b.txt: deleted by us, so mine deletes it.
	// web/c.txt: theirs takes the content of the merged branch.
	for _, step := range []struct {
		path string
		take Take
	}{{"web/a.txt", TakeTheirs}, {"web/b.txt", TakeMine}, {"web/c.txt", TakeTheirs}} {
		if err := r.ResolveConflict(ctx, head, mergeHead, step.path, step.take); err != nil {
			t.Fatalf("%s %s: %v", step.take, step.path, err)
		}
	}
	id, err := r.CommitMerge(ctx, head, mergeHead, "m")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, r.dir, "ls-tree", "-r", "--name-only", id, "web/"); got != "web/.env\nweb/c.txt" {
		t.Fatalf("tree = %q", got)
	}
	if got := fixtureGit(t, r.dir, "show", id+":web/c.txt"); got != "side c" {
		t.Fatalf("c = %q", got)
	}
	wantClean(t, r)
}

func TestResolveKeepsTheSideThatExistsAgainstTheOtherChoice(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	localCommit(t, r.dir, map[string]string{"web/a.txt": "base\n"})
	fixtureGit(t, r.dir, "checkout", "-q", "-b", "side")
	fixtureGit(t, r.dir, "rm", "-q", "web/a.txt")
	fixtureGit(t, r.dir, "commit", "-q", "-m", "side")
	mergeHead := fixtureGit(t, r.dir, "rev-parse", "HEAD")
	fixtureGit(t, r.dir, "checkout", "-q", "main")
	head := localCommit(t, r.dir, map[string]string{"web/a.txt": "main a\n"})
	gitFails(t, r.dir, "merge", "side")

	// mine keeps the file that only our side has.
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", TakeMine); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(r.dir, "web/a.txt")); got != "main a\n" {
		t.Fatalf("a = %q", got)
	}
}

func TestResolveWorkingRefusesConflictMarkers(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	head, mergeHead := openTwoFileMerge(t, r.dir, nil)
	for _, marker := range []string{"<<<<<<< HEAD", "=======", ">>>>>>> side", "||||||| base"} {
		writeTree(t, r.dir, map[string]string{"web/a.txt": "line\n" + marker + "\nmore\n"})
		err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", TakeWorking)
		var pe *PathError
		if !errors.Is(err, ErrConflictMarkers) || !errors.As(err, &pe) || pe.Path != "web/a.txt" {
			t.Fatalf("%q: err = %v", marker, err)
		}
	}
	if c, _ := r.Conflict(ctx); !slices.Equal(c.Paths, []string{"web/a.txt", "web/b.txt"}) {
		t.Fatalf("paths = %v", c.Paths)
	}
	// A line that only looks similar is no marker.
	writeTree(t, r.dir, map[string]string{"web/a.txt": "Title\n=========\n a <<<<<<< b\n"})
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", TakeWorking); err != nil {
		t.Fatal(err)
	}
}

func TestResolveRefusesWrongPathsTakesAndNonRegularFiles(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	head, mergeHead := openTwoFileMerge(t, r.dir, nil)
	for _, p := range []string{"README.md", "web/zzz.txt", "../x", "web/*", ""} {
		if err := r.ResolveConflict(ctx, head, mergeHead, p, TakeMine); err == nil {
			t.Fatalf("%q was accepted", p)
		}
	}
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", "other"); err == nil {
		t.Fatal("unknown take was accepted")
	}
	if err := os.Remove(filepath.Join(r.dir, "web/a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b.txt", filepath.Join(r.dir, "web/a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := r.ResolveConflict(ctx, head, mergeHead, "web/a.txt", TakeWorking); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("symlink: %v", err)
	}
	// a path that is a glob for another unmerged path must not resolve it
	if c, _ := r.Conflict(ctx); !slices.Equal(c.Paths, []string{"web/a.txt", "web/b.txt"}) {
		t.Fatalf("paths = %v", c.Paths)
	}
}

func TestMergeBindingToHeadAndMergeHead(t *testing.T) {
	ctx := context.Background()
	r := localFixture(t)
	head, mergeHead := openTwoFileMerge(t, r.dir, nil)
	for _, p := range []string{"web/a.txt", "web/b.txt"} {
		if err := r.ResolveConflict(ctx, head, mergeHead, p, TakeMine); err != nil {
			t.Fatal(err)
		}
	}
	// the two commits swapped are still valid ids, only the wrong ones
	if err := r.ResolveConflict(ctx, mergeHead, mergeHead, "web/a.txt", TakeMine); !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("resolve, head: %v", err)
	}
	if err := r.ResolveConflict(ctx, head, head, "web/a.txt", TakeMine); !errors.Is(err, ErrConflictChanged) {
		t.Fatalf("resolve, merge head: %v", err)
	}
	if _, err := r.CommitMerge(ctx, mergeHead, mergeHead, "m"); !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("commit, head: %v", err)
	}
	if _, err := r.CommitMerge(ctx, head, head, "m"); !errors.Is(err, ErrConflictChanged) {
		t.Fatalf("commit, merge head: %v", err)
	}
	if _, err := r.CommitMerge(ctx, "main", mergeHead, "m"); err == nil {
		t.Fatal("a name was accepted as a commit")
	}
	if _, err := r.CommitMerge(ctx, head, mergeHead, " \n"); err == nil {
		t.Fatal("an empty message was accepted")
	}
	if now, _ := r.Head(ctx); now != head {
		t.Fatal("the branch moved")
	}
	if c, _ := r.Conflict(ctx); c.Operation != OpMerge {
		t.Fatalf("the merge is no longer open: %+v", c)
	}
}

func TestMergeFunctionsRefuseOtherOperations(t *testing.T) {
	ctx := context.Background()
	for _, tc := range conflictCases {
		if tc.op == OpMerge {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			r := conflictFixture(t)
			tc.open(t, r)
			head := fixtureGit(t, r.dir, "rev-parse", "HEAD")
			err := r.ResolveConflict(ctx, head, head, "web/.env", TakeMine)
			if !errors.Is(err, ErrNotMerge) {
				t.Fatalf("resolve: %v", err)
			}
			if _, err := r.CommitMerge(ctx, head, head, "m"); !errors.Is(err, ErrNotMerge) {
				t.Fatalf("commit: %v", err)
			}
			if c, _ := r.Conflict(ctx); c.Operation != tc.op || !slices.Equal(c.Paths, []string{"web/.env"}) {
				t.Fatalf("conflict = %+v", c)
			}
		})
	}
	r := conflictFixture(t)
	head := fixtureGit(t, r.dir, "rev-parse", "HEAD")
	if err := r.ResolveConflict(ctx, head, head, "web/.env", TakeMine); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("nothing open: %v", err)
	}
}

func TestCommitMergeRefusesASecretAndLeavesTheBranch(t *testing.T) {
	for _, where := range []string{"merged branch", "local parent"} {
		t.Run(where, func(t *testing.T) {
			isolateTempDir(t, "qhost-commit-*")
			ctx := context.Background()
			f := newRemote(t)
			r, _ := cloneFixture(t, f)
			remote := fixtureGit(t, f.bare, "rev-parse", "main")
			// The value is made at run time so that no key-like text lives in the repository.
			secret := map[string]string{"web/.env": "DEMO_PASSWORD=" + strings.ReplaceAll(t.Name()+t.TempDir(), "/", "") + "\n"}
			var head, mergeHead string
			if where == "merged branch" {
				head, mergeHead = openTwoFileMerge(t, r.dir, secret)
			} else {
				localCommit(t, r.dir, secret)
				head, mergeHead = openTwoFileMerge(t, r.dir, nil)
			}
			for _, p := range []string{"web/a.txt", "web/b.txt"} {
				if err := r.ResolveConflict(ctx, head, mergeHead, p, TakeTheirs); err != nil {
					t.Fatal(err)
				}
			}
			_, err := r.CommitMerge(ctx, head, mergeHead, "m")
			var secrets *SecretsError
			if !errors.As(err, &secrets) || secrets.Scan.Findings[0].Path != "web/.env" {
				t.Fatalf("err = %v, want a *SecretsError for web/.env", err)
			}
			if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != remote {
				t.Fatalf("remote main = %s", got)
			}
			if now, _ := r.Head(ctx); now != head {
				t.Fatal("the branch moved")
			}
			if c, _ := r.Conflict(ctx); c.Operation != OpMerge || len(c.Paths) != 0 {
				t.Fatalf("merge state = %+v", c)
			}
		})
	}
}

func TestCommitMergeRefusesAPushThatIsNoFastForward(t *testing.T) {
	isolateTempDir(t, "qhost-commit-*")
	ctx := context.Background()
	f := newRemote(t)
	r, _ := cloneFixture(t, f)
	head, mergeHead := openTwoFileMerge(t, r.dir, nil)
	for _, p := range []string{"web/a.txt", "web/b.txt"} {
		if err := r.ResolveConflict(ctx, head, mergeHead, p, TakeMine); err != nil {
			t.Fatal(err)
		}
	}
	moved := f.commit(map[string]string{"other.txt": "moved\n"})
	if _, err := r.CommitMerge(ctx, head, mergeHead, "m"); !errors.Is(err, ErrPushRejected) {
		t.Fatalf("err = %v", err)
	}
	if got := fixtureGit(t, f.bare, "rev-parse", "main"); got != moved {
		t.Fatalf("remote main = %s", got)
	}
	if now, _ := r.Head(ctx); now != head {
		t.Fatal("the branch moved")
	}
}
