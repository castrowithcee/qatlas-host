package doctor

import (
	"context"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const areaProgramCheck = "program check"

// registerProgramCheck checks the units of the comparison of the installed programs as registerHelper does those of the root
// helper. The timer has to fit the schedule of the host.
func registerProgramCheck(reg *kit.Registry, env Env) error {
	c := kit.Check{ID: "program-check-unit", Title: "units of the daily comparison of the installed programs", Area: areaProgramCheck,
		Run: func(ctx context.Context) ([]kit.Finding, error) {
			timer, err := env.deployHost().WantedProgramCheckTimer()
			if err != nil {
				return nil, err
			}
			return env.socketUnits("program-check-unit.content", "the unit is missing, so nobody notices a changed program",
				unitContent{deploysetup.HeavyTurnUnitPath(), packaging.HeavyTurnUnit},
				unitContent{programcheck.ServicePath, packaging.ProgramCheckUnit}, unitContent{programcheck.TimerPath, timer})(ctx)
		}}
	return register(reg, withPlan(c, "Bring the units of the daily comparison of the installed programs to this release and to the schedule",
		func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanProgramCheck(ctx) }))
}
