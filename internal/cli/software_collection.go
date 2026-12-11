package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

type collectionFlags struct{ secretsStdin, enableDeploy bool }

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
	reg := softwareEnv.recipes()
	st, err := softwareEnv.readState()
	if err != nil {
		return hostError("software install", err)
	}
	members, err := col.Plan(c.Context(), softwareReader{softwareEnv.pkg()}, reg, st, choice, settings)
	if err != nil {
		return usageFailure(err.Error(), "Run 'qhost help software-recipes' for the questions of "+col.Name+".")
	}
	steps := collectionSteps(reg, members, flags.enableDeploy)
	unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
	if unconfirmed != nil {
		return previewCollection(c, program, col, steps, unconfirmed)
	}
	return runCollectionSteps(c, program, col, steps)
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

// previewCollection shows every change of the run with its sentence and commands, as 'host apply' does for one.
func previewCollection(c *cobra.Command, program *cobracli.Program, col recipe.Collection, steps []collectionStep, unconfirmed error) error {
	w := c.ErrOrStderr()
	pending := 0
	for i, s := range steps {
		_, _ = fmt.Fprintf(w, "\nStep %d of %d, %s: %s\n", i+1, len(steps), s.recipe, s.do)
		if s.do == recipe.DoKeep {
			_, _ = fmt.Fprintf(w, "qhost leads %s already; it stays as it is.\n", s.recipe)
			continue
		}
		plan, err := changeEnv.registry().Preview(s.action, s.args)
		if err != nil {
			if refused, ok := refusedChange(c, program, s.action, err); ok {
				return refused
			}
			return usageFailure(fmt.Sprintf("step %d, %s: %v", i+1, s.recipe, err), "Correct the arguments of the collection.")
		}
		showChangePlan(w, plan, false)
		pending++
	}
	if pending == 0 {
		_, _ = fmt.Fprintf(w, "\n%s is complete: every tool of it is led by qhost already. Nothing to do.\n", col.Title.EN)
		return nil
	}
	_, _ = fmt.Fprintf(w, "\nEach step is its own change with its own journal entry. If one stops, the steps before it stay and none after it runs.\n")
	return unconfirmed
}

// runCollectionSteps runs the changes in order and reports one row per recipe, also when one stops the run.
func runCollectionSteps(c *cobra.Command, program *cobracli.Program, col recipe.Collection, steps []collectionStep) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("software install: %w", err))
	}
	runner := changeEnv.liveRunner(journal, c.ErrOrStderr())
	report := output.Collection{Columns: []string{"step", "recipe", "do", "result", "journal_id", "error"}}
	var done []string
	var stop error
	for i, s := range steps {
		row := output.Row{"step": i + 1, "recipe": s.recipe, "do": string(s.do), "result": "kept", "journal_id": "", "error": ""}
		report.Rows = append(report.Rows, row)
		if s.do == recipe.DoKeep {
			continue
		}
		res, err := runner.Apply(c.Context(), s.action, s.args, nil)
		switch {
		case err != nil:
			row["result"], row["error"] = hostchange.ResultFailed, err.Error()
		default:
			row["result"], row["journal_id"], row["error"] = res.Entry.Result, res.Entry.ID, res.Entry.Error
			if res.Entry.Result == hostchange.ResultApplied {
				done = append(done, s.recipe)
				continue
			}
		}
		stop = fmt.Errorf("%s stopped at step %d of %d, %s: %s. Done and kept: %s. Not run: %s",
			col.Title.EN, i+1, len(steps), s.recipe, row["error"], listOrNone(done), listOrNone(recipeNames(steps[i+1:])))
		break
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), report); err != nil {
		return err
	}
	if stop != nil {
		return changeFailed(stop)
	}
	return nil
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
