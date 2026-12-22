package deploysetup

import (
	"context"
	"path"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// StationRunnerSocket is the socket of the runner of the orders of control stations, the only one of its units that is
// enabled.
const StationRunnerSocket = ownunits.StationRunner + ".socket"

// StationRunnerSocketPath and StationRunnerTemplatePath are the installed units of the station runner.
func StationRunnerSocketPath() string { return path.Join(path.Dir(UnitPath()), StationRunnerSocket) }
func StationRunnerTemplatePath() string {
	return path.Join(path.Dir(UnitPath()), ownunits.Template(ownunits.StationRunner))
}

// PlanStationRunner returns the steps that bring the units of the station runner to this program, see planSocket. They
// permit nothing: without a permission an administrator gave, the runner refuses every order.
func (h Host) PlanStationRunner(ctx context.Context) (Plan, error) {
	return h.planSocket(ctx, "Set up the station runner: a socket that only root and the user qhost may connect to, which starts "+
		"one locked-down process as root for each order of a control station. It runs only what a control station signed and "+
		"'qhost control permission' allows it; nothing is allowed by this step.",
		unitFile{StationRunnerTemplatePath(), packaging.StationRunnerServiceUnit},
		unitFile{StationRunnerSocketPath(), packaging.StationRunnerSocketUnit}), nil
}

// RefreshStationRunner carries out PlanStationRunner, as RefreshHelper does for the root helper.
func (h Host) RefreshStationRunner(ctx context.Context) error {
	plan, err := h.PlanStationRunner(ctx)
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}
