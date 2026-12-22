package deploysetup

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"
)

func TestRefreshStationRunnerInstallsItsUnitsAndPermitsNothing(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshStationRunner(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(StationRunners()) != 2 {
		t.Fatalf("runners %+v", StationRunners())
	}
	var want []string
	for _, r := range StationRunners() {
		if f.read(r.SocketPath) != string(r.SocketUnit) || f.read(r.TemplatePath) != string(r.TemplateUnit) {
			t.Errorf("the units of %s were not written as embedded", r.Socket)
		}
		want = append(want, "systemctl daemon-reload", "systemctl enable --now "+r.Socket)
		// The socket finds its template by the name alone.
		if path.Base(r.TemplatePath) != strings.TrimSuffix(r.Socket, ".socket")+"@"+".service" {
			t.Errorf("template %s does not belong to %s", r.TemplatePath, r.Socket)
		}
	}
	if !slices.Equal(*calls, want) {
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
}
