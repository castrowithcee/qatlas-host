package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

type collectionFlags struct {
	secretsStdin, enableDeploy bool
	// replace are the arguments that give up changes by hand; every install step gets them, and each only takes
	// those that name one of its files.
	replace []string
}

// installCollection sets up a collection as one change per recipe, in order: recipe.install for a missing tool,
// recipe.take-over for one that is there, nothing for one qhost leads. One change per recipe is deliberate: a
// single change would be taken back whole when its last part fails, but the finished recipes must stay. The
// first change that does not stand ends the run, and the report names it.
func installCollection(c *cobra.Command, program *cobracli.Program, col recipe.Collection, args []string, flags collectionFlags, gate *cobracli.Gate) error {
	if err := requireRoot("software install"); err != nil {
		return err
	}
	if flags.secretsStdin {
		return usageFailure(col.Title.EN+" has no secret settings", "Leave out --secrets-stdin.")
	}
	choice, settings, err := splitCollectionArgs(col, args)
	if err != nil {
		return err
	}
	reg := softwareEnv.hostRecipes()
	st, err := softwareEnv.readState()
	if err != nil {
		return hostError("software install", err)
	}
	members, err := col.Plan(c.Context(), softwareReader{softwareEnv.pkg()}, reg, st, choice, settings)
	if err != nil {
		return usageFailure(err.Error(), "Run 'qhost help software-recipes' for the questions of "+col.Name+".")
	}
	steps := collectionSteps(reg, members, flags.enableDeploy)
	if slices.ContainsFunc(members, func(m recipe.Member) bool { return m.Do != recipe.DoKeep }) {
		hintNewerRelease(c.Context(), c.ErrOrStderr())
	}
	for i := range steps {
		if steps[i].action == hostchange.ActionRecipeInstall {
			steps[i].args = append(steps[i].args, flags.replace...)
		}
	}
	changes := make([][]string, len(steps))
	for i, s := range steps {
		changes[i] = append([]string{s.action}, s.args...)
	}
	noteRecipesOver(c, changes...)
	yes := clitext.ConsentOf(program, gate)
	if !yes.Given() && !slices.ContainsFunc(steps, func(s collectionStep) bool { return s.do != recipe.DoKeep }) {
		_, err := showCollection(c, program, col, steps, false)
		return err
	}
	var shown map[int]hostchange.Plan
	show := func() error {
		shown, err = showCollection(c, program, col, steps, yes.Asks())
		return err
	}
	return yes.Change(c.ErrOrStderr(), "Set up "+col.Title.EN+" on this host with these steps?", show,
		func() error { return runCollectionSteps(c, program, col, steps, yes, shown) })
}

// splitCollectionArgs sorts key=value arguments into the answers to the questions of the collection and the
// settings of the recipes they pick.
func splitCollectionArgs(col recipe.Collection, args []string) (choice, settings map[string]string, err error) {
	choice, settings = map[string]string{}, map[string]string{}
	for _, kv := range args {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return nil, nil, usageFailure("a setting is given as key=value", "Give the question or setting as key=value, for example proxy=caddy.")
		}
		into := settings
		if slices.ContainsFunc(col.Slots, func(s recipe.Slot) bool { return s.Choice() && s.Key == k }) {
			into = choice
		}
		if _, dup := into[k]; dup {
			return nil, nil, usageFailure(fmt.Sprintf("%s is given twice", k), "Give each question and setting once.")
		}
		into[k] = v
	}
	return choice, settings, nil
}

// collectionStep is a member of the collection with the arguments of its change; a kept one has no action.
type collectionStep struct {
	recipe string
	do     recipe.Do
	action string
	args   []string
}

func collectionSteps(reg *recipe.Registry, members []recipe.Member, enableDeploy bool) []collectionStep {
	var out []collectionStep
	for _, m := range members {
		s := collectionStep{recipe: m.Recipe, do: m.Do}
		switch m.Do {
		case recipe.DoInstall:
			s.action, s.args = hostchange.ActionRecipeInstall, []string{m.Recipe}
			for k, v := range m.Settings {
				s.args = append(s.args, k+"="+v)
			}
			slices.Sort(s.args[1:])
			if rec, _ := reg.Get(m.Recipe); enableDeploy {
				if _, container := rec.Stack(); container {
					s.args = append(s.args, hostchange.OptionEnableDeploy)
				}
			}
		case recipe.DoTakeOver:
			s.action, s.args = hostchange.ActionRecipeTakeOver, []string{m.Recipe}
		}
		out = append(out, s)
	}
	return out
}

// showCollection shows every change of the run with its sentence and commands, as 'host apply' does for one, and returns
// the plans by the index of their step. asks takes the state of the host into the plans, as for a person who is asked.
func showCollection(c *cobra.Command, program *cobracli.Program, col recipe.Collection, steps []collectionStep, asks bool) (map[int]hostchange.Plan, error) {
	w := c.ErrOrStderr()
	shown := map[int]hostchange.Plan{}
	for i, s := range steps {
		_, _ = fmt.Fprintf(w, "\nStep %d of %d, %s: %s\n", i+1, len(steps), s.recipe, s.do)
		if s.do == recipe.DoKeep {
			_, _ = fmt.Fprintf(w, "qhost leads %s already; it stays as it is.\n", s.recipe)
			continue
		}
		args := append([]string{s.action}, s.args...)
		plan, err := previewPlan(args, 0)
		if err == nil && asks {
			plan, err = lookOrPreview(c.Context(), args, nil, 0)
		}
		if err != nil {
			if refused, ok := refusedChange(c, program, s.action, err); ok {
				return nil, refused
			}
			return nil, usageFailure(fmt.Sprintf("step %d, %s: %v", i+1, s.recipe, err), "Correct the arguments of the collection.")
		}
		showChangePlan(w, plan, false)
		shown[i] = plan
	}
	if len(shown) == 0 {
		_, _ = fmt.Fprintf(w, "\n%s is complete: every tool of it is led by qhost already. Nothing to do.\n", col.Title.EN)
		return nil, nil
	}
	_, _ = fmt.Fprintf(w, "\nEach step is its own change with its own journal entry. If one stops, the steps before it stay and none after it runs.\n")
	return shown, nil
}

// runCollectionSteps runs the changes in order and reports one row per recipe, also when one stops the run. shown are the
// plans a person said yes to, nil with --confirm.
func runCollectionSteps(c *cobra.Command, program *cobracli.Program, col recipe.Collection, steps []collectionStep, yes clitext.Consent, shown map[int]hostchange.Plan) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("software install: %w", err))
	}
	run := changeSteps{c: c, yes: yes, runner: changeEnv.liveRunner(journal, c.ErrOrStderr()), shown: shown}
	var rows, ids []string
	var done []string
	var stop error
	var changed []hostchange.FileChange
	for i, s := range steps {
		result, id, problem := "kept", "", ""
		if s.do != recipe.DoKeep {
			res, err := run.apply(c.Context(), i, append([]string{s.action}, s.args...), nil)
			switch {
			case err != nil:
				result, problem = hostchange.ResultFailed, err.Error()
				if refusal := new(hostchange.RefusedError); errors.As(err, &refusal) {
					changed = refusal.Changed
				}
			default:
				result, id, problem = res.Entry.Result, res.Entry.ID, res.Entry.Error
			}
		}
		rows = append(rows, strings.TrimSpace(fmt.Sprintf("%s %s: %s %s", s.recipe, s.do, result, id)))
		if id != "" {
			ids = append(ids, id)
		}
		if result == "kept" || result == hostchange.ResultApplied {
			done = append(done, s.recipe)
			continue
		}
		stop = fmt.Errorf("%s stopped at step %d of %d, %s: %s. Done and kept: %s. Not run: %s",
			col.Title.EN, i+1, len(steps), s.recipe, problem, listOrNone(done), listOrNone(recipeNames(steps[i+1:])))
		break
	}
	result, problem := hostchange.ResultApplied, ""
	if stop != nil {
		result, problem = hostchange.ResultFailed, stop.Error()
	}
	// The fields of a single change, so that the interface reads the report as any other, plus one line per step.
	if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: changedExtra(program.Format(), changed, []output.Field{
		{Name: "journal_id", Value: strings.Join(ids, ", ")},
		{Name: "action", Value: "software.install " + col.Name},
		{Name: "sentence", Value: "Set up " + col.Title.EN + "."},
		{Name: "result", Value: result},
		{Name: "reversible", Value: len(ids) > 0},
		{Name: "error", Value: problem},
		{Name: "steps", Value: listValueSep(program.Format(), rows, "; ")},
	})}); err != nil {
		return err
	}
	return collectionStopped(c, stop, changed)
}

// collectionStopped is the error of a run that a step stopped, with the differences where it was a change by hand.
func collectionStopped(c *cobra.Command, stop error, changed []hostchange.FileChange) error {
	switch {
	case stop == nil:
		return nil
	case len(changed) == 0:
		return changeFailed(stop)
	}
	showChangedFiles(c.ErrOrStderr(), changed)
	return &cli.Failure{Code: codeChangeRefused, Message: stop.Error(), Cause: stop, NextStep: changedNextStep(changed),
		AgentNextStep: "Only a person gives up a change made by hand; show the user the files and their differences."}
}

func recipeNames(steps []collectionStep) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.recipe
	}
	return out
}

func listOrNone(l []string) string {
	if len(l) == 0 {
		return "nothing"
	}
	return strings.Join(l, ", ")
}
