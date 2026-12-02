package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestNewCreatesThePrivateStateDirectory(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state", "source")
	e, err := New(Config{StateDir: state, Source: func() (Binding, error) { return Binding{}, errors.New("not used") }})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	dir := filepath.Join(state, engineDir)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Fatalf("state directory: mode %v, want a directory with 0700", info.Mode())
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("state directory after New: %v, %v; want it empty", entries, err)
	}
}

// The store resolves the state directory outside its lock, walking up to the first existing parent. A first
// access of one engine once failed with "lstat …: no such file or directory" while the first write of another
// engine created a shared parent, as with the sources of one host.
func TestFirstAccessesOfEnginesWithAFreshStateDirectory(t *testing.T) {
	const runs, engines = 200, 4
	base := t.TempDir()
	for i := range runs {
		parent := filepath.Join(base, fmt.Sprint(i), "state", "sources")
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, 2*engines)
		all := make([]*Engine, 0, engines)
		for k := range engines {
			e, err := New(Config{
				StateDir: filepath.Join(parent, fmt.Sprint(k)),
				Source:   func() (Binding, error) { return Binding{}, errors.New("not used") },
			})
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, e)
			var written atomic.Bool
			wg.Go(func() {
				<-start
				for !written.Load() {
					if _, err := e.snapshot(); err != nil {
						errs <- fmt.Errorf("read: %w", err)
						return
					}
				}
			})
			wg.Go(func() {
				<-start
				defer written.Store(true)
				if err := e.update(func(s State) (State, error) { s = normalize(s); s.Note = "first"; return s, nil }); err != nil {
					errs <- fmt.Errorf("write: %w", err)
				}
			})
		}
		close(start)
		wg.Wait()
		for _, e := range all {
			e.Close()
		}
		close(errs)
		for err := range errs {
			t.Fatalf("run %d: %v", i, err)
		}
	}
}
