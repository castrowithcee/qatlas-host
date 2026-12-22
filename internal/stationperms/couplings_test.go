package stationperms

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func couplingsAt(t *testing.T) (path string, owner uint32) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "station-couplings.json"), uint32(os.Getuid())
}

func TestRenewingACouplingChangesTheMarkOfThatStationOnly(t *testing.T) {
	path, owner := couplingsAt(t)
	mark := func(id string) string {
		t.Helper()
		m, err := Coupling(path, owner, id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	renew := func(id string) {
		t.Helper()
		if err := RenewCoupling(path, owner, id); err != nil {
			t.Fatal(err)
		}
	}
	if mark("desk") != "" {
		t.Error("a mark without a file")
	}
	renew("desk")
	renew("lab")
	desk, lab := mark("desk"), mark("lab")
	renew("desk")
	if desk == "" || lab == "" || mark("desk") == desk || mark("desk") == "" || mark("lab") != lab {
		t.Errorf("desk %q then %q, lab %q then %q", desk, mark("desk"), lab, mark("lab"))
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v: the instances of users must read it", info, err)
	}
}

// A host with rootless instances only has no folder of the deploy services, and a grant without a mark must end there too.
func TestRenewingACouplingMakesTheMissingFolder(t *testing.T) {
	path, owner := couplingsAt(t)
	path = filepath.Join(filepath.Dir(path), "missing", "f.json")
	defer syscall.Umask(syscall.Umask(0o077))
	if err := RenewCoupling(path, owner, "desk"); err != nil {
		t.Fatal(err)
	}
	if mark, err := Coupling(path, owner, "desk"); err != nil || mark == "" {
		t.Errorf("mark %q, %v", mark, err)
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("%v, %v: the instances of users must read it", info, err)
	}
}

func TestRestartedCouplingsEndWhatHadNoMark(t *testing.T) {
	path, owner := couplingsAt(t)
	if err := RestartCouplings(path, owner); err != nil {
		t.Fatal(err)
	}
	base, err := Coupling(path, owner, "desk")
	if err != nil || base == "" {
		t.Fatalf("mark %q, %v", base, err)
	}
	if err := RenewCoupling(path, owner, "desk"); err != nil {
		t.Fatal(err)
	}
	desk, _ := Coupling(path, owner, "desk")
	if lab, _ := Coupling(path, owner, "lab"); desk == base || desk == "" || lab != base {
		t.Errorf("desk %q, lab %q, base %q", desk, lab, base)
	}
}

func TestMarksOfCouplingsInDoubtAreRefusedAndKept(t *testing.T) {
	docs := map[string]string{
		"no JSON": `{`, "unknown member": `{"schema":1,"couplings":{},"more":1}`, "twice": `{"schema":1,"couplings":{"desk":"a","desk":"b"}}`,
		"no id": `{"schema":1,"couplings":{"../x":"a"}}`, "no mark": `{"schema":1,"couplings":{"desk":""}}`,
	}
	for name, doc := range formatnumtest.Cases("schema", couplingSchema, `"couplings":{}`) {
		docs["number "+name] = doc
	}
	for name, doc := range docs {
		path, owner := couplingsAt(t)
		formatnumtest.Seed(t, path, doc)
		if _, err := Coupling(path, owner, "desk"); err == nil {
			t.Errorf("%s: read", name)
		}
		if err := RenewCoupling(path, owner, "desk"); err == nil {
			t.Errorf("%s: written", name)
		}
		formatnumtest.Unchanged(t, path, doc)
	}
	path, owner := couplingsAt(t)
	if err := RenewCoupling(path, owner, "desk"); err != nil {
		t.Fatal(err)
	}
	if _, err := Coupling(path, owner+1, "desk"); !errors.Is(err, ErrCouplings) {
		t.Errorf("another owner: %v", err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := Coupling(path, owner, "desk"); !errors.Is(err, ErrCouplings) {
		t.Errorf("written by others: %v", err)
	}
}
