package cli

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A step such as ssh.port or firewall.enable is taken back at its deadline unless a new login confirms it. The take-back needs the lock that
// every change holds while it runs, so no step of a profile runs before such a change is confirmed or gone.

// refuseBesideDeadline refuses the steps of a profile while a change of the host waits for its confirmation.
func refuseBesideDeadline() error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("profile apply: %w", err))
	}
	entries, err := journal.List()
	if err != nil {
		return changeFailed(fmt.Errorf("profile apply: %w", err))
	}
	i := slices.IndexFunc(entries, hostchange.Entry.RevertOpen)
	if i < 0 {
		return nil
	}
	e := entries[i]
	return &cli.Failure{Code: output.CodeRuntime, Message: fmt.Sprintf("the change %s (%s) waits for its confirmation and is taken back at %s; nothing else of the profile runs until then",
		e.ID, e.Action, e.RevertAt.Format(time.RFC3339)),
		NextStep:      "Open a new SSH login, for ssh.port on the new port, and run 'sudo qhost host confirm " + e.ID + "' there, or wait until the change is taken back. Then run 'sudo qhost profile apply' again.",
		AgentNextStep: "Do not run this yourself; ask the user to confirm the change from a new SSH login."}
}

// checkDeadline refuses a chosen deadline outside the bounds before any step runs; 0 is none.
func checkDeadline(d time.Duration) error {
	if d == 0 || d >= hostchange.MinRevertAfter && d <= hostchange.MaxRevertAfter {
		return nil
	}
	return usageFailure(fmt.Sprintf("--revert-after must be between %s and %s", hostchange.MinRevertAfter, hostchange.MaxRevertAfter), "Use for example --revert-after 10m.")
}

// stepDeadline is the deadline of a step that is taken back unless it is confirmed, chosen in place of its own; 0 for every
// other step.
func stepDeadline(plan hostchange.Plan, chosen time.Duration) time.Duration {
	if plan.RevertAfter == 0 {
		return 0
	}
	return chosen
}

// showStepsWait says that the steps after one with a deadline wait for its confirmation.
func showStepsWait(w io.Writer, n int) {
	if n > 0 {
		_, _ = fmt.Fprintf(w, "The steps after it (%d) wait for its confirmation: confirm it, then run 'sudo qhost profile apply' again.\n", n)
	}
}
