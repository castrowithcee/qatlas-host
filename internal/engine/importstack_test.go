package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// importOf brings the stack shop into the working copy of the rig. Its files are there only between place and back.
func importOf(r *rig) (x StackImport, placed *bool) {
	placed = new(bool)
	files := []string{"shop/.env", "shop/compose.yaml", ".qatlas/qhost/shop.yaml"}
	return StackImport{Name: "shop", Folder: "shop", Paths: files, Needed: files[2:], Who: "alice (1000)",
		Place: func() error {
			*placed = true
			writeStack(r.t, r.wc, "shop")
			writeSettings(r.t, r.wc, "shop", "version: 2\n")
			r.copy.set(func(f *fakeCopy) {
				for _, p := range files {
					f.changes = append(f.changes, gitrepo.Change{Code: "??", Path: p})
				}
			})
			return nil
		},
		TakeBack: func() error {
			*placed = false
			r.copy.set(func(f *fakeCopy) { f.changes = nil })
			return errors.Join(os.RemoveAll(filepath.Join(r.wc, "shop")), os.RemoveAll(filepath.Join(r.wc, ".qatlas")))
		}}, placed
}

// An entry of a stack that is not listed and never ran goes with the next poll, so a mark set apart from the commit
// would be lost: polls run all the time here.
func TestNoPollStartsAnImportedStack(t *testing.T) {
	for range 20 {
		r := newRig(t, "web")
		r.deployAll()
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			for ctx.Err() == nil {
				_, _ = r.eng.Poll(context.Background())
			}
		}()
		x, _ := importOf(r)
		c, err := r.eng.ImportStack(t.Context(), x)
		cancel()
		<-ended
		if err != nil || c == "" {
			t.Fatalf("import = %q, %v", c, err)
		}
		r.poll()
		if st := r.stack("shop"); st.Stopped == nil || st.LastRun != nil || len(r.dep.got()) != 0 {
			t.Fatalf("shop = %+v, runs %v", st, r.dep.got())
		}
		if calls := r.copy.pathsCalls; len(calls) != 1 || calls[0].Message != "Import stack shop by alice (1000)" || !slices.Equal(calls[0].Paths, x.Paths) {
			t.Fatalf("commits = %+v", calls)
		}
	}
}

func TestARefusedImportKeepsWhatTheEngineRemembers(t *testing.T) {
	old := StackState{Removed: true, LastRun: &RunRecord{ID: "20300102T030405Z-0123abcd", Stack: "shop", Commit: commit(1), Trigger: TriggerManual, Result: ResultSucceeded}}
	for name, cause := range map[string]error{"rejected twice": gitrepo.ErrPushRejected, "a secret": &gitrepo.SecretsError{}} {
		r := newRig(t, "web")
		if err := r.eng.setStack("shop", &old); err != nil {
			t.Fatal(err)
		}
		r.copy.set(func(f *fakeCopy) { f.remote, f.pathsErrs = commit(2), []error{cause, cause} })
		x, placed := importOf(r)
		if _, err := r.eng.ImportStack(t.Context(), x); !errors.Is(err, cause) || *placed {
			t.Errorf("%s: %v, placed %v", name, err, *placed)
		}
		if st := r.stack("shop"); st.Stopped != nil || !st.Removed || st.LastRun == nil {
			t.Errorf("%s: %+v", name, st)
		}
	}
}

func TestAnImportWaitsForRunsAndRefusesATakenName(t *testing.T) {
	r := newRig(t, "web")
	release, err := r.eng.claim("web", "demo")
	if err != nil {
		t.Fatal(err)
	}
	x, placed := importOf(r)
	if _, err := r.eng.ImportStack(t.Context(), x); !errors.Is(err, ErrBusy) || *placed {
		t.Errorf("during a run: %v", err)
	}
	release()
	x.Name = "web"
	if _, err := r.eng.ImportStack(t.Context(), x); !errors.Is(err, ErrNameCollision) || *placed {
		t.Errorf("a taken name: %v", err)
	}
}
