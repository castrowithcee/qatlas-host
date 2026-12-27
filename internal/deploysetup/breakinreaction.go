package deploysetup

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// BreakInReaction is the socket and the template of the reaction to a suspicion of a break-in. Every host has them.
func BreakInReaction() StationRunner {
	return stationRunner(ownunits.BreakInReaction, packaging.BreakInReactionSocketUnit, packaging.BreakInReactionServiceUnit)
}

// PlanBreakInReaction returns the steps that bring the units of the reaction to this program, see planUnits. They switch
// nothing on: without the setting that root writes, the reaction refuses every order.
func (h Host) PlanBreakInReaction(ctx context.Context) (Plan, error) {
	r := BreakInReaction()
	plan := h.planUnits(ctx, "Set up the reaction to a suspicion of a break-in: a socket that only root and the user qhost may connect to, "+
		"which starts one process as root for each suspicion, locked down as far as the blocking tools allow. It ends the suspicious login and blocks "+
		"its address, and does nothing until 'qhost host security reaction on'.",
		unitFile{r.TemplatePath, r.TemplateUnit}, unitFile{r.SocketPath, r.SocketUnit})
	return plan, nil
}

// RefreshBreakInReaction carries out PlanBreakInReaction, as RefreshHelper does for the root helper.
func (h Host) RefreshBreakInReaction(ctx context.Context) error {
	plan, err := h.PlanBreakInReaction(ctx)
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}
