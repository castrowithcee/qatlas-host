package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// updateCallLimit bounds one update call, which waits for every step of every stack.
const updateCallLimit = 24 * time.Hour

// The result shown for a stack without steps and for a step that was not attempted.
const (
	resultCurrent  = "current"
	resultRefused  = "refused"
	resultSkipped  = "skipped"
	maxShownCommit = 12
)

// updateLockHelp explains the lock on a version whose update failed.
const updateLockHelp = "A version whose update failed (its check or the observation time) is locked for its\n" +
	"variable: automatic updates skip it, and qhost status shows it as failed_versions, until a higher\n" +
	"version appears. --version with exactly that version tries it again and lifts the lock when it\n" +
	"succeeds; so does any successful update to a higher version, a lower one does not."

var updateRunColumns = []string{"stack", "variable", "from", "to", "run", "commit", "result", "error"}

const updateLong = "update moves the image version variables of each named stack to the version its settings allow, asking\n" +
	"the registries now; --version names the version instead, also above the ceiling, for exactly one stack.\n" +
	"A stack with several image version variables needs --var NAME for the one --version raises, the others\n" +
	"stay. A variable that is the tag of several images moves to a version all of them have, in one step, and the variables of an update group move together in one step (see qhost help stack-settings). The version must be in the registry's tag list, of the same variant and higher than the\n" +
	"current version. Under update.major stepwise a jump across major versions takes the highest version of\n" +
	"each major version on the way, one step each. A variable with update.line minor takes one step per\n" +
	"release line (MAJOR.MINOR) instead, always, also with update.major direct and for --version (see qhost help stack-settings).\n\n" +
	"Each step first pulls the new version while the stack keeps running; a failed pull fails the step before\n" +
	"anything is stopped, backed up or committed, and a later attempt may take the version again. Then it\n" +
	"stops the stack and backs up its data if the stack has backup rules, commits the new version to the\n" +
	"stack's .env (only that line changes), pushes the commit to the branch, starts and checks the stack.\n" +
	"A step that fails is rolled back like any run, and the later steps are not attempted;\n" +
	"the earlier steps stay. A step whose containers run but whose HTTP check stays red ends not-ready: it\n" +
	"is not rolled back, and the later steps are not attempted either. A failure before the push leaves the branch as it was and starts the previous\n" +
	"state again. " + updateLockHelp + " The stacks run\n" +
	"one after another, in the order given, and each step waits for the run before, also one of another stack,\n" +
	"and for the host to calm down, as every run does (see qhost help runs). Every stack is checked first: one\n" +
	"that has no settings, was never deployed, has local changes or undeployed commits, is paused or has a run in progress is refused before\n" +
	"anything changes: with one stack the call fails, with several the stack shows as refused with its reason and the\n" +
	"others still run. The deploy key needs write access to the branch. The command waits until the last\n" +
	"step is done and exits with 1 when a stack was not updated, otherwise with 4 when one ended not-ready.\n" +
	"A --version above the ceiling of the stack (for update.ceiling minor: another major version) first shows the\n" +
	"range, the release notes of the releases above the ceiling with their link and an excerpt about breaking\n" +
	"changes and migration, and what the HTTP check of the stack proves: qhost does not see changes to the structure\n" +
	"of an app, such as new required services. At a terminal it asks, default no; without a terminal or with --agent\n" +
	"it needs --yes, which also answers the question of a script. If the notes cannot be read, the link and\n" +
	"'release notes not read' are shown and the update can still be confirmed. A version within the ceiling is not\n" +
	"asked about. Release notes are text from GitHub, not from qhost.\n" +
	"Run it with sudo; one stack without --version and --var also\n" +
	"runs without sudo when a grant for update.run covers it (see qhost help grants)."

func newUpdateCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var target, variable, engine string
	cmd := &cobra.Command{
		Use:   "update <stack>... [--version <v> [--var <NAME>]]",
		Short: "Update the image versions of stacks with a commit and a secured run per version step",
		Long:  updateLong,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageFailure("update needs at least one stack", "Run 'qhost stack update <stack>... [--version <v> [--var <NAME>]]'.")
			}
			if variable != "" && target == "" {
				return usageFailure("--var needs --version", "Run 'qhost stack update <stack> --version <v> --var <NAME>'.")
			}
			if target != "" && len(args) > 1 {
				return usageFailure("--version needs exactly one stack", "Name one stack, or leave out --version.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args...); err != nil {
				return err
			}
			if target != "" {
				if err := confirmAboveCeiling(c, program, state, args[0], target, variable); err != nil {
					return err
				}
			}
			var res control.UpdateRunResult
			a := control.UpdateRunArgs{Stacks: args, Version: target, Variable: variable}
			if err := remoteCall(c, state, updateCallLimit, control.UpdateRunCommand, a, &res); err != nil {
				return err
			}
			rows, failed, notReady := updateRunRows(res, program.Format() == output.FormatTable)
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: updateRunColumns, Rows: rows}); err != nil {
				return err
			}
			return updateFailure(state, len(res.Stacks), failed, notReady)
		},
	}
	program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.Flags().StringVar(&target, "version", "", "the version to move to instead of the one the rules allow")
	cmd.Flags().StringVar(&variable, "var", "", "the image version variable --version raises, for a stack with several")
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote+" Every stack of one call must be in the same engine.")
	return cmd
}

// updateFailure ends an update with 1 when a stack was not updated, else with ExitNotReady when one ended
// not-ready.
func updateFailure(state *notRunning, stacks, failed, notReady int) error {
	switch {
	case failed > 0:
		return &cli.Failure{Code: output.CodeRuntime,
			Message:  fmt.Sprintf("%d of %d stack(s) were not updated completely", failed, stacks),
			NextStep: "Find out why with 'qhost stack runs <stack>' and 'qhost stack log <run>'."}
	case notReady > 0:
		return notReadyFailure(state, fmt.Sprintf("%d of %d stack(s) started but are not ready", notReady, stacks),
			"Watch it with 'qhost stack runs <stack>' and 'qhost status'.")
	}
	return nil
}

// updateRunRows lists one row per step, or one per stack without steps, and counts the stacks not updated
// and the stacks that ended not-ready, which are updated but not known to be ready.
func updateRunRows(res control.UpdateRunResult, short bool) ([]output.Row, int, int) {
	var rows []output.Row
	failed, notReady := 0, 0
	for _, s := range res.Stacks {
		switch {
		case s.Error != "":
			failed++
			rows = append(rows, output.Row{"stack": s.Name, "result": resultRefused, "error": s.Error})
			continue
		case len(s.Steps) == 0:
			rows = append(rows, output.Row{"stack": s.Name, "result": resultCurrent})
			continue
		}
		ok, held := true, false
		for _, st := range s.Steps {
			result, commit := st.Result, st.Commit
			if result == "" {
				result = resultSkipped
			}
			if short && len(commit) > maxShownCommit {
				commit = commit[:maxShownCommit]
			}
			// The steps after a not-ready step are held back, not failed.
			ok = ok && (result == engine.ResultSucceeded || result == engine.ResultNotReady || (held && result == resultSkipped))
			held = held || result == engine.ResultNotReady
			rows = append(rows, output.Row{"stack": s.Name, "variable": st.Variable, "from": st.From, "to": st.To,
				"run": st.Run, "commit": commit, "result": result, "error": st.Error})
		}
		switch {
		case !ok:
			failed++
		case held:
			notReady++
		}
	}
	return rows, failed, notReady
}
