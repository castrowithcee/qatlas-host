package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

func TestProfileCheckComparesTheUpdatesWithTheHost(t *testing.T) {
	useUpdatesEnv(t, "ID=plan9\n", fstest.MapFS{})
	file := filepath.Join(t.TempDir(), "host.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nupdates: {automatic: true}\nfirewall: {ports: []}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "profile", "check", file, "--output", "json")
	if code != 0 || !strings.Contains(out, "differs") || !strings.Contains(out, "no package manager with automatic updates") || !strings.Contains(out, "not-supported-yet") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
}

func TestProfileHostTakesThePlaceOfTheUpdatesFromTheSchedule(t *testing.T) {
	useHostWindow(t)
	useUpdatesEnv(t, "ID=plan9\n", fstest.MapFS{})
	step, err := profileHost().SetUpUpdates(context.Background(), pkgmgr.AutoUpdates{Supported: true, Installed: true})
	s := schedule.Default()
	if place := s.Places()[2]; err != nil || len(step.Args) != 5 || step.Args[2] != strings.Join(place.Days.Names(), ",") || step.Args[4] != s.Zone {
		t.Fatalf("step %+v, %v", step, err)
	}
}
