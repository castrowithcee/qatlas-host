package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// RestorePaths records the call like CommitPaths and, unless pathsErrs says otherwise, lands a new commit; the status
// stays, because the files of the folder do.
func (f *fakeCopy) RestorePaths(_ context.Context, from string, paths []string, _ []stacks.Stack, message string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pathsCalls = append(f.pathsCalls, pathsCall{from, message, slices.Clone(paths)})
	if err := pop(&f.pathsErrs); err != nil {
		return "", err
	}
	id := commit(3000 + len(f.pathsCalls))
	f.head, f.remote = id, id
	return id, nil
}

func TestRestoreFilesCommitsForAStackThatDoesNotLoadAndRepeatsARejectedPush(t *testing.T) {
	r := commitRig(t)
	if err := os.WriteFile(filepath.Join(r.wc, "web", "compose.yaml"), []byte("services: [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.copy.set(func(f *fakeCopy) { f.remote, f.pathsErrs = commit(2), []error{gitrepo.ErrPushRejected} })
	c, err := r.eng.RestoreFiles(t.Context(), commit(1), []string{"web/compose.yaml", "web/.env"}, "alice (1000)")
	if err != nil || c != commit(3002) {
		t.Fatalf("commit = %q, %v", c, err)
	}
	for _, got := range r.copy.pathsCalls {
		if got.Head != commit(1) || got.Message != "Restore web/.env, web/compose.yaml as committed before, by alice (1000)" || !slices.Equal(got.Paths, []string{"web/.env", "web/compose.yaml"}) {
			t.Errorf("call %+v", got)
		}
	}
	if _, err := r.eng.Trigger(t.Context(), "web"); !errors.Is(err, ErrLocalChanges) {
		t.Errorf("a run of the stack: %v", err)
	}
}

func TestRestoreFilesOfTheEarlierStateAndDuringARun(t *testing.T) {
	r := commitRig(t)
	r.copy.set(func(f *fakeCopy) { f.pathsErrs = []error{gitrepo.ErrUnchanged} })
	if c, err := r.eng.RestoreFiles(t.Context(), commit(1), []string{"web/.env"}, "x"); err != nil || c != "" {
		t.Fatalf("commit = %q, %v", c, err)
	}
	release, err := r.eng.claim("web", "run")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	calls := len(r.copy.pathsCalls)
	if _, err := r.eng.RestoreFiles(t.Context(), commit(1), []string{"db/.env", "web/.env"}, "x"); !errors.Is(err, ErrRunActive) || len(r.copy.pathsCalls) != calls {
		t.Fatalf("%v, calls %+v", err, r.copy.pathsCalls[calls:])
	}
	if _, err := r.eng.RestoreFiles(t.Context(), commit(1), []string{"db/.env"}, "x"); err != nil {
		t.Fatalf("a slot stays taken after the refusal: %v", err)
	}
	if _, err := r.eng.RestoreFiles(t.Context(), commit(1), []string{"../x"}, "x"); !errors.Is(err, ErrNotChanged) {
		t.Fatalf("a path outside: %v", err)
	}
}
