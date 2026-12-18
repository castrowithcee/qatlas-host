package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// deployByPerson starts a run of the stack. A stack that is stopped and was never deployed gets its first run, but only
// when a person asks: an agent gets the refusal.
func deployByPerson(c *cobra.Command, state *notRunning, stack string) (res control.DeployResult, err error) {
	err = credentialCall(c, state, control.DeployCommand, control.DeployArgs{Stack: stack}, &res)
	if err != nil && !agentRun() && stackIsStopped(err) {
		err = credentialCall(c, state, control.DeployCommand, control.DeployArgs{Stack: stack, First: true}, &res)
	}
	return res, err
}

// stackIsStopped tells whether the service refused because the stack is stopped.
func stackIsStopped(err error) bool {
	var remote *control.Error
	return errors.As(err, &remote) && remote.Code == control.CodeStackStopped
}

// DeployFirst implements tui.FirstDeployer.
func (b *engineBackend) DeployFirst(ctx context.Context, stack string) (control.DeployResult, error) {
	return onStack(b, ctx, stack, func(c *tui.ChannelBackend) (control.DeployResult, error) { return c.DeployFirst(ctx, stack) })
}
