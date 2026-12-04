package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// callerTerminal is what requests claim about a terminal, the same test requireTerminalPerson makes. It is a
// claim for the action log and decides nothing.
func callerTerminal() bool { return stdinIsTerminal() || controllingTerminal() }

// agentRun reports --agent of the command line being run. newRoot sets it, because the flag is known only
// after parsing and a request is made far from the program.
var agentRun = func() bool { return false }

func callerAgent() bool { return agentRun() }

// recordLocal reports a finished local function of the class root to the host service for its action log; a
// non-nil changeErr is recorded as a failed attempt. The change stands whatever happens here, so a failure shows
// only as a warning; a host service that is not running leaves no entry and says so.
func recordLocal(c *cobra.Command, action string, changeErr error) {
	warnLocal(c.ErrOrStderr(), recordLocalCtx(c.Context(), action, changeErr))
}

// recordLocalCtx is recordLocal for a caller that has a context and no command, such as the terminal interface,
// whose context carries its claims (a terminal, no agent). It returns the failure to record instead of showing it.
func recordLocalCtx(ctx context.Context, action string, changeErr error) error {
	result := control.HostResultApplied
	if changeErr != nil {
		result = control.HostResultFailed
	}
	return call(ctx, hostEndpoint(), control.HostLocalCommand, control.HostLocalArgs{Action: action, Result: result}, nil)
}

func warnLocal(w io.Writer, err error) {
	if err == nil {
		return
	}
	msg := err.Error()
	if errors.Is(err, client.ErrNotRunning) {
		msg = "the host service is not running"
	}
	_, _ = fmt.Fprintf(w, "warning: the change is not in the action log: %s\n", msg)
}

// recordedApply runs apply and records it as the local function action.
func recordedApply(c *cobra.Command, action string, apply func(context.Context) error) error {
	err := apply(c.Context())
	recordLocal(c, action, err)
	return err
}

// recordMove reports a move of a stack folder; a move that failed at its first step changed nothing.
func recordMove(ctx context.Context, failedStep string, cause error) {
	if failedStep != "down" {
		_ = recordLocalCtx(ctx, control.LocalSourceMove, cause)
	}
}
