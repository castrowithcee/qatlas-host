package cli

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// callerLoginStart is when the SSH login this process runs in began.
func callerLoginStart() (time.Time, error) { return hostchange.LoginStart("/proc", os.Getpid()) }

// callerLoginPort is the port of the host that the SSH login this process runs in came in on.
func callerLoginPort() (int, error) { return hostchange.LoginPort("/proc", os.Getpid()) }

// callerLoginAddr is the address that the SSH login this process runs in came from.
func callerLoginAddr() (netip.Addr, error) { return hostchange.LoginAddr("/proc", os.Getpid()) }

const hostConfirmLong = "Confirms a change that 'host apply --revert-after' made, so that the root helper does not take it back at its\n" +
	"deadline: it marks the journal entry as confirmed and deletes the order with its timer. Only a new login shows\n" +
	"that logging in still works after the change, so the command must run in an SSH login that began after the\n" +
	"change stood: it finds the sshd process of the connection above itself and refuses when that began earlier.\n" +
	"A change of the SSH port (ssh.port) is confirmed only from a login that came in on the new port, and the closing\n" +
	"of SSH to the outside (ssh.close-external) only from a login that came from the network of the VPN.\n" +
	"A change that did not finish, because its process ended, cannot be confirmed and is taken back, and neither\n" +
	"can one that did not succeed and could not be restored.\n" +
	"A shell in tmux or screen, a console and an SSH login that was already open are refused; there is no option to\n" +
	"skip this check. Only a person at a terminal may confirm: --agent and a process without a terminal are\n" +
	"refused. The result shows the journal id, the action, its sentence, the deadline and when it was confirmed."

func newHostConfirmCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "confirm <journal-id>",
		Short: "Confirm a change from a new login so it is not taken back at its deadline (needs root)",
		Long:  hostConfirmLong,
		Args:  exactlyOne("journal id"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireTerminalPerson(program, "confirming a change",
				"Ask the person who runs the host to open a new SSH login and run 'sudo qhost host confirm <journal-id>' there."); err != nil {
				return err
			}
			if err := requireRoot("host confirm"); err != nil {
				return err
			}
			journal, err := changeEnv.openJournal()
			if err != nil {
				return hostError("host confirm", err)
			}
			e, err := changeEnv.runner(journal).Confirm(args[0], changeEnv.loginStart)
			if err != nil {
				return confirmFailed(args[0], err)
			}
			var warning string
			if err := changeEnv.orders().Remove(c.Context(), e.ID); err != nil {
				// The order then finds the entry confirmed when it fires and removes itself without a change.
				warning = "the order was not deleted and ends itself at the deadline: " + err.Error()
				fmt.Fprintf(c.ErrOrStderr(), "warning: %s\n", warning)
			}
			fmt.Fprint(c.ErrOrStderr(), "The change stands; the root helper does not take it back.\n")
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "journal_id", Value: e.ID},
				{Name: "action", Value: e.Action},
				{Name: "sentence", Value: e.Sentence},
				{Name: "revert_at", Value: timeField(e.RevertAt)},
				{Name: "confirmed_at", Value: timeField(e.ConfirmedAt)},
				{Name: "warning", Value: warning},
			}})
		},
	}
}

// confirmFailed explains a refused confirmation of the change id with the next step.
func confirmFailed(id string, err error) error {
	switch {
	case errors.Is(err, hostchange.ErrNoNewLogin):
		return &cli.Failure{Code: output.CodePermission, Message: "host confirm: " + err.Error(), Cause: err,
			NextStep: "Open a new SSH connection to this host and run 'sudo qhost host confirm " + id + "' directly in it, " +
				"not in tmux or screen, before the deadline. If no new login succeeds, do nothing: the change is taken back at its deadline.",
			AgentNextStep: "Do not run this yourself; ask the user to confirm from a new SSH login."}
	case errors.Is(err, hostchange.ErrUnfinished):
		return &cli.Failure{Code: output.CodeRuntime, Message: "host confirm: " + err.Error(), Cause: err,
			NextStep:      "Wait for the deadline, or take back what stands of the change now with 'sudo qhost host undo " + id + "'. Then make the change again.",
			AgentNextStep: "Do not run this yourself; tell the user that the change did not finish."}
	case errors.Is(err, hostchange.ErrNotRestored):
		return &cli.Failure{Code: output.CodeRuntime, Message: "host confirm: " + err.Error(), Cause: err,
			NextStep:      "Take back what stands of the change with 'sudo qhost host undo " + id + "'. Then make the change again.",
			AgentNextStep: "Do not run this yourself; tell the user that the change did not succeed and is not taken back."}
	case errors.Is(err, hostchange.ErrNoOpenRevert):
		return &cli.Failure{Code: output.CodeNotFound, Message: "host confirm: " + err.Error(), Cause: err,
			NextStep: "List the changes with 'sudo qhost host journal': a change without revert_at, or one that is confirmed, undone or taken back, needs no confirmation."}
	}
	return hostError("host confirm", err)
}

// showRevertAt says how a change with a deadline is confirmed.
func showRevertAt(c *cobra.Command, e hostchange.Entry) {
	if !e.RevertAt.IsZero() {
		fmt.Fprintf(c.ErrOrStderr(), "Unless it is confirmed from a new SSH login with 'sudo qhost host confirm %s', the root helper takes the change back at %s.\n",
			e.ID, e.RevertAt.Format(time.RFC3339))
	}
}
