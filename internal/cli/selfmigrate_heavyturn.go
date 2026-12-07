package cli

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const heavyTurnName = "heavy-turn-unit"

// heavyTurnTransition installs the template unit that lets a service of the system take its turn in the line of
// heavy tasks, on hosts that ran an earlier release: the program replaces the unit on every update, and an earlier
// self-update does not know it. The unit is not started here; a service of the system wants it.
var heavyTurnTransition = transition{
	name: heavyTurnName,
	done: func(_ context.Context, root string) (bool, error) { return deployHost(root).HeavyTurnCurrent(), nil },
	apply: func(ctx context.Context, root string) error {
		h := deployHost(root)
		onUndo(ctx, func(ctx context.Context) error { return h.Reload(ctx) })
		if err := h.RefreshHeavyTurn(ctx); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: installed %s\n", heavyTurnName, deploysetup.HeavyTurnUnitPath())
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{deploysetup.HeavyTurnUnitPath()}, nil
	},
}
