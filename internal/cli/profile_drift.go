package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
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
			p := &profileRun{c: c, program: program, secrets: secrets, block: strings.Join(args, ""), revertAfter: revertAfter, yes: clitext.ConsentOf(program, gate)}
			return p.confirmed()
		},
	}
	cmd.Flags().DurationVar(&revertAfter, "revert-after", 0, "take a new SSH port or a firewall that is turned on back after this time unless a new login confirms it (default 10m)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func installsARecipe(s profile.Step) bool { return s.Action == hostchange.ActionRecipeInstall }

// nameUnplanned names what stays as it is, of every building block or only of block when it is not empty.
func nameUnplanned(w io.Writer, drifts []profile.Drift, block string) {
	for _, d := range drifts {
		if block != "" && d.Block != block {
			continue
		}
		open, notes := d.Unplanned()
		if len(d.Steps) == 0 {
			for _, message := range open {
				_, _ = fmt.Fprintf(w, "%s stays as it is: %s\n", d.Block, message)
			}
			continue
		}
		for _, part := range append(open, notes...) {
			_, _ = fmt.Fprintln(w, part)
		}
	}
}

// profileRun is one run of 'profile apply'.
type profileRun struct {
	c           *cobra.Command
	program     *cobracli.Program
	secrets     *redact.Redactor
	block       string
	revertAfter time.Duration
	yes         clitext.Consent
	steps       []profile.Step
	// shown are the plans that the person who is asked saw, by the index of their step; nil with --confirm.
	shown map[int]hostchange.Plan
}

func (p *profileRun) planned() ([]profile.Drift, []profile.Step, error) {
	drifts, err := profileDrifts(p.c)
	if err != nil {
		return nil, nil, err
	}
	steps, err := profile.PlannedSteps(drifts, p.block)
	if errors.Is(err, profile.ErrNoBlock) {
		err = usageFailure(err.Error(), "Run 'qhost profile show' for the building blocks of this host.")
	}
	return drifts, steps, err
}

// confirmed gets the yes for the steps that are needed now and runs them.
func (p *profileRun) confirmed() error {
	w := p.c.ErrOrStderr()
	drifts, steps, err := p.planned()
	if err != nil {
		return err
	}
	p.steps = steps
	nameUnplanned(w, drifts, p.block)
	if slices.ContainsFunc(steps, installsARecipe) {
		hintNewerRelease(p.c.Context(), w)
	}
	changes := make([][]string, len(steps))
	for i, s := range steps {
		changes[i] = append([]string{s.Action}, s.Args...)
	}
	noteRecipesOver(p.c, changes...)
	if len(steps) == 0 {
		return p.run()
	}
	if err := refuseBesideDeadline("sudo qhost profile apply"); err != nil {
		return err
	}
	what := "this host"
	if p.block != "" {
		what = p.block + " of this host"
	}
	return p.yes.Change(w, "Bring "+what+" to the assigned profiles with these steps?", p.show, func() error {
		if p.shown != nil {
			_, now, err := p.planned()
			if err == nil {
				err = refuseBesideDeadline("sudo qhost profile apply")
			}
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(now, p.steps) {
				if p.steps = now; len(now) > 0 {
					return clitext.ErrShownChanged
				}
			}
		}
		return p.run()
	})
}

func (p *profileRun) show() error {
	w, shown := p.c.ErrOrStderr(), map[int]hostchange.Plan{}
	for i, s := range p.steps {
		plan, err := profilehost.Describe(changeEnv.registry(), s)
		deadline := profilehost.StepDeadline(plan, p.revertAfter)
		plan.RevertAfter = cmp.Or(deadline, plan.RevertAfter)
		if err == nil && p.yes.Asks() && !s.ByPerson() { // a step with an input is planned with a placeholder for it only
			plan, err = lookOrPreview(p.c.Context(), append([]string{s.Action}, s.Args...), nil, deadline)
		}
		if err != nil {
			if refused, ok := refusedChange(p.c, p.program, s.Action, err); ok {
				return refused
			}
			return changeFailed(fmt.Errorf("profile apply: %w", err))
		}
		shown[i] = plan
		_, _ = fmt.Fprintf(w, "\nStep %d of %d, %s\n", i+1, len(p.steps), s.Action)
		showChangePlan(w, plan, false)
		showStepInput(w, s)
		if plan.RevertAfter > 0 {
			showStepsWait(w, len(p.steps)-i-1)
			break
		}
	}
	if p.yes.Asks() {
		p.shown = shown
	}
	return nil
}

// run runs the changes in order and reports one row for each that ran, also when one stops the run. It ends at a change
// with a deadline.
func (p *profileRun) run() error {
	rows := []output.Row{}
	var stop error
	// Every input is asked before the first step runs, so that a mistyped password changes nothing.
	inputs, err := stepInputs(p.c, p.secrets, p.steps)
	if err != nil {
		return err
	}
	if len(p.steps) > 0 {
		results, err := p.runSteps(inputs)
		if err != nil {
			return err
		}
		for i, r := range results {
			rows = append(rows, output.Row{"action": r.Step.Action, "result": r.Result, "journal_id": r.Entry.ID, "error": r.Problem, "revert_at": timeField(r.Entry.RevertAt)})
			switch {
			case r.Result != hostchange.ResultApplied:
				stop = fmt.Errorf("profile apply stopped at step %d of %d, %s: %s", i+1, len(p.steps), r.Step.Action, r.Problem)
			case !r.Entry.RevertAt.IsZero():
				showRevertAt(p.c, r.Entry)
				showStepsWait(p.c.ErrOrStderr(), len(p.steps)-i-1)
			}
		}
	}
	if err := output.Encode(p.c.OutOrStdout(), p.program.Format(), output.Collection{Columns: []string{"action", "result", "journal_id", "error", "revert_at"}, Rows: rows}); err != nil {
		return err
	}
	if stop != nil {
		return changeFailed(stop)
	}
	return nil
}

func (p *profileRun) runSteps(inputs [][]byte) ([]profilehost.StepResult, error) {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return nil, changeFailed(fmt.Errorf("profile apply: %w", err))
	}
	w, ctx := p.c.ErrOrStderr(), p.c.Context()
	run := changeSteps{c: p.c, yes: p.yes, runner: changeEnv.liveRunner(journal, w), shown: p.shown}
	return profilehost.RunStepsWith(ctx, run.runner, p.steps, p.revertAfter, func(i int, s profile.Step) (hostchange.Result, error) {
		showStepPort(w, s)
		return run.apply(context.WithoutCancel(ctx), i, append([]string{s.Action}, s.Args...), inputs[i])
	}), nil
}
