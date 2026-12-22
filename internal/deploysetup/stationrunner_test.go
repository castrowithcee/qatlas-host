package deploysetup

import (
	"context"
	"path"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/packaging"
)

func TestRefreshStationRunnerInstallsItsUnitsAndPermitsNothing(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshStationRunner(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.read(StationRunnerSocketPath()) != string(packaging.StationRunnerSocketUnit) || f.read(StationRunnerTemplatePath()) != string(packaging.StationRunnerServiceUnit) {
		t.Fatal("the units were not written as embedded")
	}
	if want := "systemctl daemon-reload|systemctl enable --now " + StationRunnerSocket; strings.Join(*calls, "|") != want {
		t.Fatalf("commands %q, want %q", *calls, want)
	}
	plan, err := f.host.PlanStationRunner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Commands() {
		if strings.Contains(c, "station-permissions") {
			t.Errorf("the plan touches the permissions: %s", c)
		}
	}
	// The socket finds its template by the name alone.
	if path.Base(StationRunnerTemplatePath()) != strings.TrimSuffix(StationRunnerSocket, ".socket")+"@"+".service" {
		t.Errorf("template %s does not belong to %s", StationRunnerTemplatePath(), StationRunnerSocket)
	}
}
