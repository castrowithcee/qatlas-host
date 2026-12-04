package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// ResolveConflict records the call and takes the path out of the conflict, as the real one does.
func (f *fakeCopy) ResolveConflict(_ context.Context, head, mergeHead, path string, take gitrepo.Take) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.conflict.Paths, path) {
		return &gitrepo.PathError{Path: path, Err: gitrepo.ErrNotConflicted}
	}
	f.calls = append(f.calls, "resolve:"+path+":"+string(take)+":"+head[:4]+":"+mergeHead[:4])
	f.conflict.Paths = slices.DeleteFunc(slices.Clone(f.conflict.Paths), func(p string) bool { return p == path })
	return nil
}

func (f *fakeCopy) MergeHead(context.Context) (string, error) { return commit(2), nil }

// CommitMerge records the message and ends the merge.
func (f *fakeCopy) CommitMerge(_ context.Context, _, _, message string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.conflict.Paths) > 0 {
		return "", &gitrepo.PathError{Path: f.conflict.Paths[0], Err: gitrepo.ErrUnmerged}
	}
	f.calls = append(f.calls, "merge:"+message)
	f.conflict = gitrepo.Conflict{}
	f.head, f.remote = commit(4000), commit(4000)
	return commit(4000), nil
}

func mergeRig(t *testing.T) *rig {
	r := changesRig(t)
	r.copy.set(func(f *fakeCopy) {
		f.conflict = gitrepo.Conflict{Operation: gitrepo.OpMerge, Paths: []string{"web/.env", "db/.env"}}
	})
	return r
}

func TestResolveConflictHoldsOnlyTheStackOfThePathAndWakes(t *testing.T) {
	r := mergeRig(t)
	release, err := r.eng.claim("db", "run")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.eng.ResolveConflict(t.Context(), commit(1), commit(2), "web/.env", gitrepo.TakeMine); err != nil {
		t.Fatalf("resolve with a run elsewhere = %v", err)
	}
	if len(r.eng.wake) != 1 || !slices.Contains(r.copy.calls, "resolve:web/.env:mine:0000:0000") {
		t.Fatalf("wake = %d, calls = %v", len(r.eng.wake), r.copy.calls)
	}
	if err := r.eng.ResolveConflict(t.Context(), commit(1), commit(2), "db/.env", gitrepo.TakeTheirs); err != ErrRunActive {
		t.Fatalf("resolve in the stack that runs = %v", err)
	}
	release()
}

func TestResolveConflictDoesNotNeedTheStackToLoad(t *testing.T) {
	r := mergeRig(t)
	// markers in a compose file keep the stack from loading, and resolving is what repairs it
	if err := os.WriteFile(filepath.Join(r.wc, "web", "compose.yaml"), []byte("<<<<<<< HEAD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.eng.ResolveConflict(t.Context(), commit(1), commit(2), "web/.env", gitrepo.TakeMine); err != nil {
		t.Fatal(err)
	}
}

func TestCommitMergeHoldsEveryStackAndNamesThePerson(t *testing.T) {
	r := mergeRig(t)
	r.copy.set(func(f *fakeCopy) { f.conflict.Paths = nil })
	release, err := r.eng.claim("db", "run")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.eng.CommitMerge(t.Context(), commit(1), commit(2), "alice (1000)"); err != ErrRunActive {
		t.Fatalf("commit during a run = %v", err)
	}
	release()
	c, err := r.eng.CommitMerge(t.Context(), commit(1), commit(2), "alice (1000)")
	if err != nil || c != commit(4000) {
		t.Fatalf("commit = %q, %v", c, err)
	}
	want := "merge:Merge commit " + commit(2)[:12] + " by alice (1000)"
	if !slices.Contains(r.copy.calls, want) || len(r.eng.wake) != 1 {
		t.Fatalf("calls = %v, wake = %d", r.copy.calls, len(r.eng.wake))
	}
}

func TestCommitMergeRefusesAStackThatDoesNotLoad(t *testing.T) {
	r := mergeRig(t)
	r.copy.set(func(f *fakeCopy) { f.conflict.Paths = nil })
	if err := os.WriteFile(filepath.Join(r.wc, "db", "compose.yaml"), []byte("services: [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := r.eng.CommitMerge(t.Context(), commit(1), commit(2), "x")
	if !errors.Is(err, ErrUnreadable) || !strings.Contains(err.Error(), "db") {
		t.Fatalf("commit = %v", err)
	}
	for _, c := range r.copy.calls {
		if strings.HasPrefix(c, "merge:") {
			t.Fatal("merged anyway")
		}
	}
}

func TestMergeStateIsEmptyUnlessAMergeIsOpen(t *testing.T) {
	r := mergeRig(t)
	if h, m, err := r.eng.MergeState(t.Context()); err != nil || h != commit(1) || m != commit(2) {
		t.Fatalf("merge state = %q %q %v", h, m, err)
	}
	r.copy.set(func(f *fakeCopy) { f.conflict.Operation = gitrepo.OpRebase })
	if h, m, err := r.eng.MergeState(t.Context()); err != nil || h != "" || m != "" {
		t.Fatalf("merge state of a rebase = %q %q %v", h, m, err)
	}
}
