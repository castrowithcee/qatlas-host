package hostchange

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// ErrPlanChanged says that the plan of a run is not the one a person was shown. Nothing of it ran.
var ErrPlanChanged = errors.New("the plan is not the one that was shown, because the host or the input changed it")

// journalIDLabel stands in a shown command for the ID of the journal entry, which every run has anew.
const journalIDLabel = "<journal id>"

// Look plans an action as Apply would now, with the commands that the state of the host decides, and refuses what Apply
// refuses before its first command. It changes nothing and lets go of the lock of the journal, so that a person has time
// to decide. The plan is only for showing and for ApplyShown. A nil secret stands for an input that is not given yet: the
// commands then show placeholders, and unless the action has LooksWithoutSecret they are those of Preview.
func (r *Runner) Look(ctx context.Context, id string, args []string, secret []byte) (Plan, error) {
	if def, ok := r.Registry.Lookup(id); ok && def.WantsSecret && secret == nil {
		secret = def.placeholder()
		if !def.LooksWithoutSecret {
			j, err := r.jobOf(id, args, secret)
			return shownPlan(j.plan, ""), err
		}
	}
	return r.look(ctx, func() (job, error) { return r.jobOf(id, args, secret) })
}

// LookUndo is Look for the undo of a journal entry.
func (r *Runner) LookUndo(ctx context.Context, journalID string) (Plan, error) {
	return r.look(ctx, func() (job, error) {
		orig, _, plan, err := r.undoPlan(ctx, journalID)
		plan.RevertAfter = 0
		return job{action: orig.Action, args: orig.Args, plan: plan, undoOf: orig.ID}, err
	})
}

// ApplyShown is Apply for a plan that a person confirmed: when the plan of this run is another one, it ends with
// ErrPlanChanged before the first command and before the journal has an entry.
func (r *Runner) ApplyShown(ctx context.Context, id string, args []string, secret []byte, shown Plan) (Result, error) {
	j, err := r.jobOf(id, args, secret)
	if err != nil {
		return Result{}, err
	}
	j.shown = &shown
	return r.run(ctx, j)
}

// UndoShown is ApplyShown for the undo of a journal entry.
func (r *Runner) UndoShown(ctx context.Context, journalID string, shown Plan) (Result, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	return r.undoLocked(ctx, journalID, false, &shown)
}

func (r *Runner) look(ctx context.Context, jobOf func() (job, error)) (Plan, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Plan{}, err
	}
	defer unlock()
	j, err := jobOf()
	if err != nil {
		return Plan{}, err
	}
	_, e, _, err := r.begin(context.WithValue(ctx, lookKey{}, true), &j)
	if err != nil {
		return Plan{}, err
	}
	return shownPlan(j.plan, e.ID), nil
}

// begin makes the job ready under a new journal ID: it refuses what must not run, captures the previous state and fixes
// the commands. It returns the context of the run and the entry to write; nothing is changed yet.
func (r *Runner) begin(ctx context.Context, j *job) (context.Context, Entry, func(string) string, error) {
	ctx = context.WithValue(withRecipeVault(withActor(ctx, r.SudoUID), r.Vault), runnerKey{}, r)
	for _, c := range j.plan.Commands {
		if err := validateCommand(c); err != nil {
			return ctx, Entry{}, nil, err
		}
	}
	scrub := scrubber(j.plan.Commands, j.plan.Redact, j.secret)
	if err := r.refuseBesideUnfinished(*j); err != nil {
		return ctx, Entry{}, nil, err
	}
	now := r.Now().UTC()
	id, err := newID(now)
	if err != nil {
		return ctx, Entry{}, nil, err
	}
	ctx = withDeadline(withEntryID(ctx, id), j.plan.RevertAfter > 0)
	prev, err := j.capture(ctx, scrub)
	if err != nil {
		return ctx, Entry{}, nil, err
	}
	return ctx, Entry{
		ID: id, Time: now, Action: j.action, Args: j.args, Sentence: j.plan.Sentence,
		Commands: displays(j.plan.Commands), Result: ResultPending, SudoUID: r.SudoUID, Station: r.Station, Automatic: r.Automatic,
		Reversible: j.reversible && j.undoOf == "", NotReversible: j.plan.NotReversible, Previous: prev,
		Check: CheckNone, UndoOf: j.undoOf,
	}, scrubber(j.plan.Commands, j.plan.Redact, j.secret), nil
}

type lookKey struct{}

// looksOnly says that a capture runs for Look, so it must not even make a file of qhost itself.
func looksOnly(ctx context.Context) bool { return ctx.Value(lookKey{}) != nil }

// shownPlan is what a person sees of a plan: it holds no secret and nothing that could run it.
func shownPlan(p Plan, journalID string) Plan {
	out := Plan{Sentence: p.Sentence, RevertAfter: p.RevertAfter, NotReversible: p.NotReversible}
	for _, c := range p.Commands {
		c.Argv = slices.Clone(c.Argv)
		for i, a := range c.Argv {
			if journalID != "" {
				c.Argv[i] = strings.ReplaceAll(a, journalID, journalIDLabel)
			}
		}
		if len(c.Secret) > 0 {
			c.Secret = []byte(DefaultPreviewSecret)
		}
		out.Commands = append(out.Commands, c)
	}
	return out
}

// SameShown compares what a person sees of two plans: the sentence, the commands with a placeholder for each secret, and
// the deadline.
func SameShown(a, b Plan) bool {
	return a.Sentence == b.Sentence && a.RevertAfter == b.RevertAfter && slices.Equal(displays(a.Commands), displays(b.Commands))
}
