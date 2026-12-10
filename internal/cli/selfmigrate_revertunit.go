package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

const revertUnitName = "revert-order-units"

// revertUnitTransition brings the service files of open orders that an earlier release wrote to the text of this one,
// where the helper may change the firewall of the host. An order gets its service file when it is made, not with the
// update, so an order that is open at the update would otherwise run with the old text. The timers stay as they are.
var revertUnitTransition = transition{
	name: revertUnitName,
	done: func(_ context.Context, root string) (bool, error) {
		stale, err := revertOrders(root).StaleServices()
		return len(stale) == 0, err
	},
	apply: func(ctx context.Context, root string) error {
		h := deployHost(root)
		onUndo(ctx, func(ctx context.Context) error { return h.Reload(ctx) })
		o := revertOrders(root)
		stale, err := o.StaleServices()
		if err != nil || len(stale) == 0 {
			return err
		}
		if err := o.RefreshServices(); err != nil {
			return err
		}
		if err := h.Reload(ctx); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: renewed %d service files of open orders\n", revertUnitName, len(stale))
		return nil
	},
	paths: func(_ context.Context, root string) ([]string, []string) {
		stale, _ := revertOrders(root).StaleServices()
		rel := make([]string, len(stale))
		for i, p := range stale {
			rel[i] = strings.TrimPrefix(p, root)
		}
		return rel, nil
	},
}

func revertOrders(root string) roothelper.Orders {
	return roothelper.Orders{Dir: filepath.Join(root, roothelper.DefaultUnitDir)}
}
