package deploysetup

import (
	"context"
	"path"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// StationRunner is one runner of the orders of control stations: its socket, the only one of its units that is enabled,
// and the template the socket starts for each order.
type StationRunner struct {
	Socket, SocketPath, TemplatePath string
	SocketUnit, TemplateUnit         []byte
}

// StationRunners are the runner without network and the one with it, for updates, recipes and profiles. Every host has both.
func StationRunners() []StationRunner {
	return []StationRunner{
		stationRunner(ownunits.StationRunner, packaging.StationRunnerSocketUnit, packaging.StationRunnerServiceUnit),
		stationRunner(ownunits.StationRunnerNet, packaging.StationRunnerNetSocketUnit, packaging.StationRunnerNetServiceUnit),
	}
}

func stationRunner(name string, socket, template []byte) StationRunner {
	dir := path.Dir(UnitPath())
	return StationRunner{Socket: name + ".socket", SocketPath: path.Join(dir, name+".socket"),
		TemplatePath: path.Join(dir, ownunits.Template(name)), SocketUnit: socket, TemplateUnit: template}
}

// PlanStationRunner returns the steps that bring the units of the station runners to this program, see planSocket. They
// permit nothing: without a permission an administrator gave, the runners refuse every order.
func (h Host) PlanStationRunner(ctx context.Context) (Plan, error) {
	plan := Plan{sentence: "Set up the station runner: two sockets that only root and the user qhost may connect to, which start " +
		"one process as root for each order of a control station, locked down as far as its actions allow. The second has the " +
		"network and runs only updates, recipes and profiles. They run only what a control station signed and 'qhost control permission' " +
		"allows it; nothing is allowed by this step."}
	for _, r := range StationRunners() {
		plan.Steps = append(plan.Steps, h.planSocket(ctx, "", unitFile{r.TemplatePath, r.TemplateUnit}, unitFile{r.SocketPath, r.SocketUnit}).Steps...)
	}
	return plan, nil
}

// RefreshStationRunner carries out PlanStationRunner, as RefreshHelper does for the root helper.
func (h Host) RefreshStationRunner(ctx context.Context) error {
	plan, err := h.PlanStationRunner(ctx)
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}
