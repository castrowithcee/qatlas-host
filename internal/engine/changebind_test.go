package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

func TestBindChangesHashesEachFileAndVerifyFindsAnyDifference(t *testing.T) {
	r := changesRig(t)
	env := filepath.Join(r.wc, "web", ".env")
	if err := os.WriteFile(env, []byte("A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: " M", Path: "web/.env"}, {Code: " D", Path: "web/old.txt"}, {Code: "UU", Path: "db/.env"}}
	})
	b, err := r.eng.BindChanges(t.Context(), []string{"web/.env", "web/old.txt"}, true)
	if err != nil || len(b.Hashes) != 2 || b.Head != commit(1) {
		t.Fatalf("binding = %+v, %v", b, err)
	}
	if err := r.eng.VerifyChanges(t.Context(), []string{"web/.env", "web/old.txt"}, true, b); err != nil {
		t.Fatalf("unchanged: %v", err)
	}
	if err := os.WriteFile(env, []byte("A=2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.eng.VerifyChanges(t.Context(), []string{"web/.env", "web/old.txt"}, true, b); !errors.Is(err, ErrBindingChanged) {
		t.Fatalf("changed file: %v", err)
	}
	if err := os.WriteFile(env, []byte("A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(env, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.eng.VerifyChanges(t.Context(), []string{"web/.env", "web/old.txt"}, true, b); !errors.Is(err, ErrBindingChanged) {
		t.Fatalf("changed mode: %v", err)
	}
	// An unresolved merge is refused for both actions.
	for _, commit := range []bool{true, false} {
		if _, err := r.eng.BindChanges(t.Context(), []string{"db/.env"}, commit); !errors.Is(err, gitrepo.ErrUnmerged) {
			t.Errorf("unmerged, commit=%v: %v", commit, err)
		}
	}
}

func TestBindChangesDoesNotFollowLinksAndBoundsTheSize(t *testing.T) {
	r := changesRig(t)
	web := filepath.Join(r.wc, "web")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(web, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "x"), filepath.Join(web, "link")); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(web, "big.bin")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxBoundFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{{Code: "??", Path: "web/out/x"}, {Code: "??", Path: "web/link"}, {Code: "??", Path: "web/big.bin"}}
	})
	for _, commit := range []bool{true, false} {
		if _, err := r.eng.BindChanges(t.Context(), []string{"web/out/x"}, commit); !errors.Is(err, gitrepo.ErrNotRegular) {
			t.Errorf("a link in a parent, commit=%v: %v", commit, err)
		}
		if _, err := r.eng.BindChanges(t.Context(), []string{"web/big.bin"}, commit); !errors.Is(err, ErrTooLarge) {
			t.Errorf("a large file, commit=%v: %v", commit, err)
		}
	}
	if _, err := r.eng.BindChanges(t.Context(), []string{"web/link"}, true); !errors.Is(err, gitrepo.ErrNotRegular) {
		t.Errorf("a link to commit: %v", err)
	}
	if _, err := r.eng.BindChanges(t.Context(), []string{"web/link"}, false); err != nil {
		t.Errorf("a link to discard: %v", err)
	}
}
