package service_test

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// A runtime database the service cannot use never stops it: it starts, leaves the file as it is and shows no
// runtime store, and the state check names the file.
func TestServiceStartsWithoutAnUnusableRuntimeDatabase(t *testing.T) {
	for name, seed := range map[string]func(t *testing.T, path string){
		"foreign": func(t *testing.T, path string) {
			if err := os.WriteFile(path, make([]byte, 4096), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"link": func(t *testing.T, path string) {
			target := filepath.Join(t.TempDir(), "elsewhere")
			if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := &storageFixture{p: &peers{}}
			h := newHarness(t)
			f.h = h
			path := runtimedb.Path(h.state)
			if err := os.MkdirAll(h.state, 0o700); err != nil {
				t.Fatal(err)
			}
			seed(t, path)
			before, _ := os.Lstat(path)
			h.run(nil, withPeers(t, f.p, &atomic.Pointer[control.Registry]{}), func(*service.Config) {})
			if _, ok := f.overview(t)[runtimedb.File]; ok {
				t.Error("the overview shows a runtime database that was not opened")
			}
			after, err := os.Lstat(path)
			if err != nil || after.Size() != before.Size() || after.Mode() != before.Mode() {
				t.Errorf("the file changed: %v %v", after, err)
			}
			if refusals := service.StateRefusals(h.state); len(refusals) == 0 {
				t.Error("the state check does not name the runtime database")
			}
		})
	}
}
