package cli

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// deployRootTransition and deployServiceTransitions live apart from the register so that a test release can
// replace the register file and keep them.
//
// deployRootTransition moves the deploy service of earlier releases to root. It keeps the user and group
// qhost-deploy: 'update migrate' removes them after the run, once the service has restarted as root. It is done when
// they are gone, so a host that keeps them names the transition until then.
var deployRootTransition = transition{
	name: "deploy-service-as-root",
	done: func(_ context.Context, root string) (bool, error) {
		old, err := deployHost(root).HasAccountSetup()
		return !old, err
	},
	apply: func(ctx context.Context, root string) error {
		h := deployHost(root)
		// Before the move, so that a move that fails half way applies the restored rules again too.
		onUndo(ctx, func(ctx context.Context) error { return h.UndoMoveToRoot(ctx, reportOf(ctx)) })
		if err := h.MoveToRoot(ctx, reportOf(ctx)); err != nil {
			return err
		}
		// The channel directory is root's now; what the old service left in it would stop the new one.
		return h.RemoveStaleChannel()
	},
	paths: func(context.Context, string) ([]string, []string) { return deploysetup.MoveToRootPaths() },
}

// deployServiceTransitions are the transitions of the deploy service, which its start step runs. They change only
// what the deploy service owns, so they are safe before it opens its channel.
var deployServiceTransitions = []transition{deployRootTransition, orphanIDsTransition, stackGitTransition}

// deployHost is the real host below root, or the host tests set up.
func deployHost(root string) deploysetup.Host {
	h := deploySetup.host
	h.Root = root
	return h
}
