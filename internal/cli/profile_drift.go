package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
)

// profileEnvOf is the access of the building blocks to the host for compare and apply; tests replace it.
var profileEnvOf = profileHost

func profileDrifts(c *cobra.Command) ([]profile.Drift, error) {
	drifts, err := profilehost.Compare(c.Context(), profileDir(), profileEnvOf())
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "the assigned profiles cannot be compared with the host: " + err.Error(),
			NextStep: "Fix or remove the profile the message names with 'sudo qhost profile assign' or 'sudo qhost profile unassign'."}
	}
	return drifts, nil
}

func newProfileCompare(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "compare",
		Short: "Show where this host differs from its assigned profiles",
		Long: "compare reads the host and prints, for each building block of the wanted state, its layer and status: fits; differs, with\n" +
			"what differs and the steps that would fix it; needs-root, when only root can read it; or not-read, when reading failed. A\n" +
			"step is an action of the host with its arguments, as 'sudo qhost host apply' takes it and as a proposal can name it. A\n" +
			"block that differs without a step is only shown: qhost has no action for it, or someone else leads that setup. A block\n" +
			"that fits can name what else is worth knowing, such as an open port that qhost never closes. The command changes nothing. Run it with sudo to compare the blocks that need root too. The host\n" +
			"service makes the same comparison without root every 15 minutes for the Overview. A host without an assigned profile\n" +
			"prints nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			drifts, err := profileDrifts(c)
			if err != nil {
				return err
			}
			rows := []output.Row{}
			for _, d := range drifts {
				rows = append(rows, output.Row{"block": d.Block, "layer": string(d.Layer), "status": string(d.Status), "message": d.Message,
					"steps": stepValue(program.Format(), d.Steps)})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"block", "layer", "status", "message", "steps"}, Rows: rows})
		},
	}
}

// stepValue is the steps as a structure for JSON and TOON, and as text in the table.
func stepValue(f output.Format, steps []profile.Step) any {
	if !structuredFormat(f) {
		text := make([]string, len(steps))
		for i, s := range steps {
			text[i] = strings.Join(append([]string{s.Action}, s.Args...), " ")
		}
		return strings.Join(text, "; ")
	}
	out := make([]any, len(steps))
	for i, s := range steps {
		args := make([]any, len(s.Args))
		for n, a := range s.Args {
			args[n] = a
		}
		step := map[string]any{"action": s.Action, "args": args}
		if len(s.Keys) > 0 {
			keys := make([]any, len(s.Keys))
			for n, k := range s.Keys {
				keys[n] = k
			}
			step["keys"] = keys
		}
		if s.Password {
			step["password"] = true
		}
		if s.Port != nil {
			step["port"] = portValue(*s.Port)
		}
		out[i] = step
	}
	return out
}

func newProfileApply(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var revertAfter time.Duration
	cmd := &cobra.Command{
		Use:   "apply [block] [--revert-after <duration>]",
		Short: "Bring this host to its assigned profiles (needs sudo)",
		Long: "apply compares the host with its assigned profiles as 'qhost profile compare' does and runs the steps that fix the\n" +
			"differences, all of them or only those of the named building block. Each step is its own change of the host with the same\n" +
			"rules, journal entry and undo as with 'qhost host apply'. The command shows every sentence and the exact commands first;\n" +
			"without --confirm it stops there and changes nothing (exit code 2). A new administrator gets the initial password you\n" +
			"enter before the first step runs, hidden at a terminal and twice, else one line of standard input each. The first step that does not stand ends the run, and\n" +
			"the ones before it stay. A difference without a step is named and left as it is. Every port that is closed is a step of its\n" +
			"own, shown with its reason and what listens on it. A new port of SSH and a firewall that is turned on are taken back after\n" +
			"10 minutes (--revert-after sets another time from 1m to 24h) unless a new login confirms them, for the port on that port.\n" +
			"The run ends at that step, and no other one runs while a change waits for its confirmation.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile apply"); err != nil {
				return err
			}
			if err := checkDeadline(revertAfter); err != nil {
				return err
			}
			drifts, err := profileDrifts(c)
			if err != nil {
				return err
			}
			steps, err := profile.PlannedSteps(drifts, strings.Join(args, ""))
			if errors.Is(err, profile.ErrNoBlock) {
				return usageFailure(err.Error(), "Run 'qhost profile show' for the building blocks of this host.")
			}
			nameUnplanned(c.ErrOrStderr(), drifts, strings.Join(args, ""))
			if slices.ContainsFunc(steps, func(s profile.Step) bool { return s.Action == hostchange.ActionRecipeInstall }) {
				hintNewerRelease(c.Context(), c.ErrOrStderr())
			}
			changes := make([][]string, len(steps))
			for i, s := range steps {
				changes[i] = append([]string{s.Action}, s.Args...)
			}
			noteRecipesOver(c, changes...)
			if len(steps) > 0 {
				if err := refuseBesideDeadline(); err != nil {
					return err
				}
				if unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil }); unconfirmed != nil {
					return previewProfileSteps(c, program, steps, revertAfter, unconfirmed)
				}
			}
			return runProfileSteps(c, program, secrets, steps, revertAfter)
		},
	}
	cmd.Flags().DurationVar(&revertAfter, "revert-after", 0, "take a new SSH port or a firewall that is turned on back after this time unless a new login confirms it (default 10m)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// shownOnly are the differences without a step and the notes that a block with steps can still hold.
var shownOnly = append([]string{profile.RecipeByHand, profile.SSHStaysHardened, profile.SSHPortByHand, profile.FirewallByHand,
	profile.FirewallExtraByHand, profile.FirewallSSHShut}, profile.FirewallNotes...)

// nameUnplanned names what stays as it is, of every building block or only of block when it is not empty.
func nameUnplanned(w io.Writer, drifts []profile.Drift, block string) {
	for _, d := range drifts {
		if block != "" && d.Block != block {
			continue
		}
		if (d.Status == profile.StatusDiffers || d.Status == profile.StatusUnread) && len(d.Steps) == 0 {
			_, _ = fmt.Fprintf(w, "%s stays as it is: %s\n", d.Block, d.Message)
			continue
		}
		for _, part := range strings.Split(d.Message, "; ") {
			if len(d.Steps) > 0 && slices.ContainsFunc(shownOnly, func(p string) bool { return strings.HasPrefix(part, p) }) {
				_, _ = fmt.Fprintln(w, part)
			}
		}
	}
}

func previewProfileSteps(c *cobra.Command, program *cobracli.Program, steps []profile.Step, revertAfter time.Duration, unconfirmed error) error {
	for i, s := range steps {
		plan, err := previewStep(s)
		if err == nil {
			plan.RevertAfter = cmp.Or(stepDeadline(plan, revertAfter), plan.RevertAfter)
		}
		if err != nil {
			if refused, ok := refusedChange(c, program, s.Action, err); ok {
				return refused
			}
			return changeFailed(fmt.Errorf("profile apply: %w", err))
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "\nStep %d of %d, %s\n", i+1, len(steps), s.Action)
		showChangePlan(c.ErrOrStderr(), plan, false)
		showStepInput(c.ErrOrStderr(), s)
		if plan.RevertAfter > 0 {
			showStepsWait(c.ErrOrStderr(), len(steps)-i-1)
			break
		}
	}
	return unconfirmed
}

// runProfileSteps runs the changes in order and reports one row for each that ran, also when one stops the run. It ends
// at a change with a deadline.
func runProfileSteps(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, steps []profile.Step, revertAfter time.Duration) error {
	rows := []output.Row{}
	var stop error
	// Every input is asked before the first step runs, so that a mistyped password changes nothing.
	inputs, err := stepInputs(c, secrets, steps)
	if err != nil {
		return err
	}
	if len(steps) > 0 {
		journal, err := changeEnv.openJournal()
		if err != nil {
			return changeFailed(fmt.Errorf("profile apply: %w", err))
		}
		runner := changeEnv.liveRunner(journal, c.ErrOrStderr())
		for i, s := range steps {
			result, id, problem := hostchange.ResultFailed, "", ""
			plan, _ := previewStep(s) // Apply reports why a step cannot be planned
			showStepPort(c.ErrOrStderr(), s)
			runner.RevertAfter = stepDeadline(plan, revertAfter)
			var entry hostchange.Entry
			if res, err := runner.Apply(c.Context(), s.Action, s.Args, inputs[i]); err != nil {
				problem = err.Error()
			} else {
				entry = res.Entry
				result, id, problem = entry.Result, entry.ID, entry.Error
			}
			rows = append(rows, output.Row{"action": s.Action, "result": result, "journal_id": id, "error": problem, "revert_at": timeField(entry.RevertAt)})
			if result != hostchange.ResultApplied {
				stop = fmt.Errorf("profile apply stopped at step %d of %d, %s: %s", i+1, len(steps), s.Action, problem)
				break
			}
			if !entry.RevertAt.IsZero() {
				showRevertAt(c, entry)
				showStepsWait(c.ErrOrStderr(), len(steps)-i-1)
				break
			}
		}
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"action", "result", "journal_id", "error", "revert_at"}, Rows: rows}); err != nil {
		return err
	}
	if stop != nil {
		return changeFailed(stop)
	}
	return nil
}
