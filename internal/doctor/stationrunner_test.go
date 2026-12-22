package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

func TestStationRunnerUnitsAreRepairedByThePlanOfTheUpdate(t *testing.T) {
	f := newFixture(t)
	f.want("station-runner-unit", kit.SeverityOK)
	for _, r := range deploysetup.StationRunners() {
		_ = os.Remove(filepath.Join(f.root, r.SocketPath))
		f.want("station-runner-unit.content", kit.SeverityError)
		_, rep := f.repair("station-runner-unit.content")
		if !strings.Contains(strings.Join(rep.Display, "|"), "write "+r.SocketPath+" (mode 0644)|systemctl daemon-reload|") {
			t.Fatalf("display %v", rep.Display)
		}
		f.write(r.SocketPath, r.SocketUnit, 0o644)
	}
}

func TestDamagedPermissionsAreSetAsideWithoutARestart(t *testing.T) {
	f := newFixture(t)
	f.want("station-permissions", kit.SeverityOK)
	f.write(stationperms.FilePath, []byte("{"), 0o644)
	var got []string
	f.env.SetAside = func(_ context.Context, src, dst string) error { got = []string{src, dst}; return nil }
	f.want("station-permissions.file", kit.SeverityError)
	finding, rep := f.repair("station-permissions.file")
	if strings.Contains(finding.Cause, f.root) || len(rep.Display) != 1 || !strings.Contains(rep.Display[0], hostchange.ActionStateAside) {
		t.Fatalf("finding %+v, display %v", finding, rep.Display)
	}
	if err := rep.Run(t.Context()); err != nil || len(got) != 2 || got[0] != stationperms.FilePath {
		t.Fatalf("set aside %v, error %v", got, err)
	}
	f.write(stationperms.FilePath, []byte(`{"schema":1,"permissions":[]}`), 0o666)
	f.want("station-permissions.file", kit.SeverityError)
}

func TestUnreadableEndOfTheRemovedOrdersIsReported(t *testing.T) {
	f := newFixture(t)
	f.dir(filepath.Dir(stationrun.DefaultDir), 0o755)
	f.dir(stationrun.DefaultDir, 0o700)
	f.want("station-orders", kit.SeverityOK)
	f.write(stationrun.DefaultDir+"/removed-until.json", []byte("{"), 0o600)
	f.want("station-orders.removed-until", kit.SeverityError)
}

func TestDamagedCouplingsAreSetAside(t *testing.T) {
	f := newFixture(t)
	f.want("station-couplings", kit.SeverityOK)
	f.write(stationperms.CouplingsPath, []byte("{"), 0o644)
	var got []string
	f.env.SetAside = func(_ context.Context, src, dst string) error {
		got = []string{src, dst}
		return os.Remove(filepath.Join(f.root, src))
	}
	f.want("station-couplings.file", kit.SeverityError)
	finding, rep := f.repair("station-couplings.file")
	if err := rep.Run(t.Context()); err != nil || strings.Contains(finding.Cause, f.root) || len(got) != 2 || got[0] != stationperms.CouplingsPath {
		t.Fatalf("finding %+v, set aside %v, error %v", finding, got, err)
	}
	f.want("station-couplings", kit.SeverityOK)
	info, err := os.Stat(filepath.Join(f.root, stationperms.CouplingsPath))
	if err != nil {
		t.Fatal(err)
	}
	if mark, err := stationperms.Coupling(filepath.Join(f.root, stationperms.CouplingsPath), info.Sys().(*syscall.Stat_t).Uid, "desk"); err != nil || mark == "" {
		t.Errorf("a grant without a mark would count again: %q, %v", mark, err)
	}
}
