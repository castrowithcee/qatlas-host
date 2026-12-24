package profilehost

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Describe plans a step for its confirmation. One with keys is planned with them, so that the sentence names their
// fingerprints; the password is a placeholder.
func Describe(reg *hostchange.Registry, s profile.Step) (hostchange.Plan, error) {
	if !s.ByPerson() {
		return reg.Preview(s.Action, s.Args)
	}
	input, err := Input(s, []byte(hostchange.DefaultPreviewSecret))
	if err != nil {
		return hostchange.Plan{}, err
	}
	return reg.Describe(s.Action, s.Args, input)
}

// StepDeadline is the deadline of a step that is taken back unless it is confirmed, chosen in place of its own; 0 for
// every other step.
func StepDeadline(plan hostchange.Plan, chosen time.Duration) time.Duration {
	if plan.RevertAfter == 0 {
		return 0
	}
	return chosen
}

// StepResult is what became of a step that ran: a result of package hostchange and, unless it was applied, the problem.
// Entry is its entry in the journal, the zero Entry when it was refused before anything ran.
type StepResult struct {
	Step            profile.Step
	Result, Problem string
	Entry           hostchange.Entry
}

// RunSteps runs the steps in their order with r, each with its input and before called first. The run ends at the first
// step that does not stand, at one with a deadline and before the next one once ctx is done; a step that runs goes to its
// end.
func RunSteps(ctx context.Context, r *hostchange.Runner, steps []profile.Step, inputs [][]byte, revertAfter time.Duration, before func(profile.Step)) []StepResult {
	var out []StepResult
	for i, s := range steps {
		if ctx.Err() != nil {
			break
		}
		before(s)
		plan, _ := Describe(r.Registry, s) // Apply reports why a step cannot be planned
		r.RevertAfter = StepDeadline(plan, revertAfter)
		done := StepResult{Step: s, Result: hostchange.ResultFailed}
		if res, err := r.Apply(context.WithoutCancel(ctx), s.Action, s.Args, inputs[i]); err != nil {
			done.Problem = err.Error()
		} else {
			done.Entry = res.Entry
			done.Result, done.Problem = res.Entry.Result, res.Entry.Error
		}
		out = append(out, done)
		if done.Result != hostchange.ResultApplied || !done.Entry.RevertAt.IsZero() {
			break
		}
	}
	return out
}
