package engine

import (
	"context"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func (f *fakeCopy) Conflict(context.Context) (gitrepo.Conflict, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.conflict, nil
}

// AbortConflict records the call and clears the conflict, as the real abort does.
func (f *fakeCopy) AbortConflict(_ context.Context, expect gitrepo.Conflict) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.conflict.Open() {
		return gitrepo.ErrNoConflict
	}
	if f.conflict.Operation != expect.Operation || !slices.Equal(f.conflict.Paths, expect.Paths) {
		return gitrepo.ErrConflictChanged
	}
	f.calls = append(f.calls, "abort:"+expect.Operation)
	f.conflict = gitrepo.Conflict{}
	return nil
}

func TestUnmergedPathsAreListedAsConflicts(t *testing.T) {
	r := changesRig(t)
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: "UU", Path: "web/.env"}, {Code: "AA", Path: "db/.env"}, {Code: " M", Path: "db/x"}}
	})
	got, err := r.eng.Changes(t.Context())
	if err != nil || len(got) != 3 || got[0].Kind != ChangeConflict || got[1].Kind != ChangeModified || got[2].Kind != ChangeConflict {
		t.Fatalf("changes = %+v, %v", got, err)
	}
}

func TestAbortOfAnOpenOperationHoldsEveryStack(t *testing.T) {
	r := changesRig(t)
	want := gitrepo.Conflict{Operation: gitrepo.OpMerge, Paths: []string{"web/.env"}}
	r.copy.set(func(f *fakeCopy) { f.conflict = want })
	release, err := r.eng.claim("db", "run")
	if err != nil {
		t.Fatal(err)
	}
	// db is not in the path, but a merge can change every file
	if err := r.eng.AbortConflict(t.Context(), want); err != ErrRunActive {
		t.Fatalf("abort = %v", err)
	}
	release()
	if err := r.eng.AbortConflict(t.Context(), gitrepo.Conflict{Operation: gitrepo.OpMerge}); err != ErrConflictChanged {
		t.Fatalf("abort of another conflict = %v", err)
	}
	if err := r.eng.AbortConflict(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.eng.Conflict(t.Context()); got.Open() || !slices.Contains(r.copy.calls, "abort:merge") {
		t.Fatalf("conflict = %+v, calls = %v", got, r.copy.calls)
	}
	if err := r.eng.AbortConflict(t.Context(), want); err != ErrNoConflict {
		t.Fatalf("abort without a conflict = %v", err)
	}
}

func TestAbortWithoutAnOperationHoldsOnlyTheStacksOfTheUnmergedPaths(t *testing.T) {
	r := changesRig(t)
	want := gitrepo.Conflict{Paths: []string{"web/.env"}}
	r.copy.set(func(f *fakeCopy) { f.conflict = want })
	release, err := r.eng.claim("db", "run")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.eng.AbortConflict(t.Context(), want); err != nil {
		t.Fatalf("abort with a run elsewhere = %v", err)
	}
	release()
	r.copy.set(func(f *fakeCopy) { f.conflict = want })
	release, err = r.eng.claim("web", "run")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := r.eng.AbortConflict(t.Context(), want); err != ErrRunActive {
		t.Fatalf("abort = %v", err)
	}
	if got, _ := r.eng.Conflict(t.Context()); !got.Open() {
		t.Fatal("a refused abort changed the conflict")
	}
}
