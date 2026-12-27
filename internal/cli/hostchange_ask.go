package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// hostChange is one change by an action of the host as a command asks for it.
type hostChange struct {
	// args are the action and its arguments.
	args []string
	// question names the effect to the person at the terminal, who saw the plan before.
	question    string
	revertAfter time.Duration
	// live takes the output of a plan that shows it; nil is standard error.
	live io.Writer
	// secret is the secret input when the command has it already. Else input gives it once the change is confirmed, and
	// without input it comes from standard input.
	secret []byte
	input  func() ([]byte, error)
	// before runs once the change is confirmed, before its input is read.
	before func() error
	// fields, built once the change ran, join the report only if the change stands.
	fields func() []output.Field
	// shown is the plan the person saw last; nil when --confirm was given.
	shown *hostchange.Plan
}

// changeCommand is what the changes of one command line share.
type changeCommand struct {
	c       *cobra.Command
	program *cobracli.Program
	secrets *redact.Redactor
	yes     clitext.Consent
}

// applyChange shows the plans of the changes, gets the yes for them and runs them in order; the last one is what the
// command is for and has the question, the ones before it prepare it. With --confirm nothing is shown and asked. Where
// nobody can answer it ends after the plans, which are then built without the state of the host. A yes counts for the
// plans that were shown: when the plan of a run is another one, it is shown and asked before anything of it runs.
func applyChange(c *cobra.Command, program *cobracli.Program, secrets *redact.Redactor, yes clitext.Consent, changes ...hostChange) error {
	for _, h := range changes {
		if _, ok := changeEnv.registry().Lookup(h.args[0]); !ok {
			return usageFailure(fmt.Sprintf("unknown action %q", h.args[0]), "Use an action id that 'qhost help host-admin' lists.")
		}
	}
	cc := changeCommand{c: c, program: program, secrets: secrets, yes: yes}
	left := changes
	show := func() error {
		for i := range left {
			if err := cc.show(&left[i], i == 0); err != nil {
				return err
			}
		}
		return nil
	}
	run := func() error {
		for ; len(left) > 0; left = left[1:] {
			if err := cc.run(&left[0]); err != nil {
				return err
			}
		}
		return nil
	}
	return yes.Change(c.ErrOrStderr(), changes[len(changes)-1].question, show, run)
}

// show prints the plan of a change. For a person who is asked it is the plan as it would run now, unless a change before
// it has to run first; it then may refuse the change like a run does.
func (cc changeCommand) show(h *hostChange, first bool) error {
	def, _ := changeEnv.registry().Lookup(h.args[0])
	noteRecipesOver(cc.c, h.args)
	plan, err := cc.plan(h, first)
	if err != nil {
		return changeProblem(cc.c, cc.program, h.args[0], err)
	}
	h.shown = &plan
	given := cc.yes.Asks() && (h.secret != nil || h.input != nil)
	showChangePlan(cc.c.ErrOrStderr(), plan, def.WantsSecret && !given)
	showLabelNote(cc.c, h.args)
	return nil
}

func (cc changeCommand) plan(h *hostChange, first bool) (hostchange.Plan, error) {
	if cc.yes.Asks() {
		plan, err := lookAtChange(cc.c.Context(), h.args, h.secret, h.revertAfter)
		if err == nil || first {
			return plan, err
		}
	}
	return previewPlan(h.args, h.revertAfter)
}

// previewPlan is the plan of an action without the state of the host: a secret input is a placeholder, so standard input
// is not read, the journal is not opened and nothing runs.
func previewPlan(args []string, revertAfter time.Duration) (hostchange.Plan, error) {
	plan, err := changeEnv.registry().Preview(args[0], args[1:])
	if err == nil && revertAfter != 0 {
		plan.RevertAfter = revertAfter
	}
	if err == nil {
		err = hostchange.CheckRevertAfter(plan)
	}
	return plan, err
}

// lookAtChange is the plan of an action as it would run now.
func lookAtChange(ctx context.Context, args []string, secret []byte, revertAfter time.Duration) (hostchange.Plan, error) {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return hostchange.Plan{}, err
	}
	runner := changeEnv.runner(journal)
	runner.RevertAfter = revertAfter
	return runner.Look(ctx, args[0], args[1:], secret)
}

// run makes a confirmed change and prints its report.
func (cc changeCommand) run(h *hostChange) error {
	def, _ := changeEnv.registry().Lookup(h.args[0])
	if h.shown == nil {
		noteRecipesOver(cc.c, h.args)
	}
	if h.before != nil {
		if err := h.before(); err != nil {
			return err
		}
		h.before = nil
	}
	if err := cc.readInput(h, def); err != nil {
		return err
	}
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("host apply: %w", err))
	}
	live := h.live
	if live == nil {
		live = cc.c.ErrOrStderr()
	}
	runner := changeEnv.liveRunner(journal, live)
	runner.RevertAfter = h.revertAfter
	res, err := applyAsShown(cc.c.Context(), runner, h.args, h.secret, h.shown)
	switch {
	case errors.Is(err, hostchange.ErrPlanChanged):
		return clitext.ErrShownChanged
	case err != nil:
		return changeProblem(cc.c, cc.program, h.args[0], err)
	}
	var standing []output.Field
	if res.Entry.Result == hostchange.ResultApplied && h.fields != nil {
		standing = h.fields()
	}
	return finishChange(cc.c, cc.program, res, standing...)
}

// readInput gets the secret input of a confirmed change where its command has none yet.
func (cc changeCommand) readInput(h *hostChange, def hostchange.Definition) (err error) {
	switch {
	case !def.WantsSecret || h.secret != nil:
	case h.input != nil:
		h.secret, err = h.input()
	default:
		h.secret, err = readActionSecret(def.ID, cc.secrets)
	}
	return err
}

// applyAsShown runs an action; with shown only when its plan is still that one.
func applyAsShown(ctx context.Context, r *hostchange.Runner, args []string, secret []byte, shown *hostchange.Plan) (hostchange.Result, error) {
	if shown == nil {
		return r.Apply(ctx, args[0], args[1:], secret)
	}
	return r.ApplyShown(ctx, args[0], args[1:], secret, *shown)
}

// changeProblem reports a change that did not begin.
func changeProblem(c *cobra.Command, program *cobracli.Program, action string, err error) error {
	if refused, ok := refusedChange(c, program, action, err); ok {
		return refused
	}
	var arg *hostchange.ArgumentError
	if errors.As(err, &arg) {
		return usageFailure(err.Error(), "Correct the arguments of the action.")
	}
	return changeFailed(fmt.Errorf("host apply: %w", err))
}

// addPlanFlag adds the option of the terminal interface, which reads the plan of a command that has the terminal and
// asks for itself. The option is hidden: a person only answers no.
func addPlanFlag(cmd *cobra.Command, planOnly *bool) {
	cmd.Flags().BoolVar(planOnly, "plan", false, "show what the command would do and change nothing, without a question")
	_ = cmd.Flags().MarkHidden("plan")
	cmd.MarkFlagsMutuallyExclusive("plan", "confirm")
}

// undoChange takes a change of the journal back, on the way of applyChange.
func undoChange(c *cobra.Command, program *cobracli.Program, yes clitext.Consent, id string) error {
	problem := func(err error) error {
		if refused, ok := refusedChange(c, program, "", err); ok {
			return refused
		}
		return changeFailed(fmt.Errorf("host undo: %w", err))
	}
	var shown *hostchange.Plan
	show := func() error {
		journal, err := changeEnv.openJournal()
		if err != nil {
			return problem(err)
		}
		runner, plan := changeEnv.runner(journal), hostchange.Plan{}
		if yes.Asks() {
			plan, err = runner.LookUndo(c.Context(), id)
		} else {
			plan, err = runner.PreviewUndo(id)
		}
		if err != nil {
			return problem(err)
		}
		shown = &plan
		showChangePlan(c.ErrOrStderr(), plan, false)
		return nil
	}
	run := func() error {
		journal, err := changeEnv.openJournal()
		if err != nil {
			return problem(err)
		}
		runner, res := changeEnv.runner(journal), hostchange.Result{}
		if shown == nil {
			res, err = runner.Undo(c.Context(), id)
		} else {
			res, err = runner.UndoShown(c.Context(), id, *shown)
		}
		switch {
		case errors.Is(err, hostchange.ErrPlanChanged):
			return clitext.ErrShownChanged
		case err != nil:
			return problem(err)
		}
		return finishChange(c, program, res)
	}
	return yes.Change(c.ErrOrStderr(), "Take back the change "+plainText(id)+" with these commands?", show, run)
}

// applyQuestion is the question of an action that a person named with its arguments.
func applyQuestion(args []string) string {
	return "Run " + shortText(strings.Join(args, " ")) + " on this host as shown?"
}

// changeSteps runs one action after another whose plans a person saw together, each with its own journal entry. The plan
// of a later one can depend on what an earlier one did, so where it is no longer the shown one, it is shown and asked
// again before it runs.
type changeSteps struct {
	c      *cobra.Command
	yes    clitext.Consent
	runner *hostchange.Runner
	// shown are the plans by the key of their step; nil when the person was not shown them by this command.
	shown map[int]hostchange.Plan
}

// errStepDeclined is the answer no to a step whose plan was asked again.
var errStepDeclined = &cli.Failure{Code: output.CodeConfirmationDeclined, Usage: true, Message: "confirmation was declined; the changes before it stay",
	NextStep: "Run the command again to go on with what is left."}

func (s changeSteps) apply(ctx context.Context, key int, args []string, secret []byte) (hostchange.Result, error) {
	shown, asked := s.shown[key]
	if !asked {
		return applyAsShown(ctx, s.runner, args, secret, nil)
	}
	for {
		res, err := applyAsShown(ctx, s.runner, args, secret, &shown)
		if !errors.Is(err, hostchange.ErrPlanChanged) {
			return res, err
		}
		if shown, err = s.runner.Look(ctx, args[0], args[1:], secret); err != nil {
			return hostchange.Result{}, err
		}
		_, _ = io.WriteString(s.c.ErrOrStderr(), clitext.ShownChangedNote)
		showChangePlan(s.c.ErrOrStderr(), shown, false)
		if err := s.yes.Ask(applyQuestion(args)); err != nil {
			var f *cli.Failure
			if errors.As(err, &f) && f.Code == output.CodeConfirmationDeclined {
				return hostchange.Result{}, errStepDeclined
			}
			return hostchange.Result{}, err
		}
	}
}

// lookOrPreview is the plan of a step for a person: as it would run now, or without the state of the host where that
// refuses it, because a step before it has to run first.
func lookOrPreview(ctx context.Context, args []string, secret []byte, revertAfter time.Duration) (hostchange.Plan, error) {
	if plan, err := lookAtChange(ctx, args, secret, revertAfter); err == nil {
		return plan, nil
	}
	return previewPlan(args, revertAfter)
}
