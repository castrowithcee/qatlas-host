package hostchange

import (
	"context"
	"time"
)

// finish writes the entry of a run that ended and reports it.
func (r *Runner) finish(ctx context.Context, j job, e Entry, scrub func(string) string) Result {
	e.EndedAt = r.Now().UTC()
	res := Result{Entry: e, Warning: scrub(j.plan.notice(e))}
	if e.NotRestored {
		res.NotRestored = e
	}
	if err := r.Journal.Write(e); err != nil {
		res.Warning = joinWarning(res.Warning, "the journal entry could not be completed: "+err.Error())
	} else if err := r.cancelRevert(ctx, j.plan, e); err != nil {
		res.Warning = joinWarning(res.Warning, "the order to take the change back was not deleted and ends itself at the deadline: "+scrub(err.Error()))
	}
	if err := r.Journal.Prune(KeepEntries); err != nil {
		res.Warning = joinWarning(res.Warning, "the journal could not be pruned: "+err.Error())
	}
	if r.Record != nil {
		audit := AuditEntry{
			ID: e.ID, Time: e.Time, Action: e.Action, Sentence: e.Sentence, Commands: e.Commands,
			Result: e.Result, SudoUID: e.SudoUID, Reversible: e.Reversible, UndoOf: e.UndoOf,
			Deadline: j.byDeadline, TakenBack: j.takenBack, Station: e.Station,
		}
		if err := r.Record(audit); err != nil {
			res.Warning = joinWarning(res.Warning, "the audit entry is missing: "+scrub(err.Error()))
		}
	}
	return res
}

// settle sets the result of a run: without a problem the change stands, else it is taken back from the previous state of
// the entry. failed is the index of the command that failed. It returns what the person has to know about a change that
// was taken back.
func (r *Runner) settle(ctx context.Context, j job, e *Entry, problem string, failed int, scrub func(string) string) (notice string) {
	e.Result = ResultApplied
	ordered := e.RevertAt
	if problem != "" {
		e.RevertAt = time.Time{}
	}
	switch {
	case problem == "":
	case j.plan.TakesBack:
		e.Error, e.Result = problem, ResultFailed
	case failed == 0 && !j.plan.PartialSteps:
		// No step of this plan stood, so there is nothing of this run to take back. Restoring anyway could
		// act on a state this run did not make, such as an account of the same name that appeared since
		// the previous state was recorded.
		e.Error = problem + "; nothing was taken back because no step of this change completed"
		e.Result = ResultFailed
	default:
		e.Error, e.Result = problem, ResultFailed
		rerr := ""
		if notice, rerr = r.restore(ctx, j, e.Previous, scrub); rerr != "" {
			e.Error += "; restore failed: " + rerr
			if j.plan.RevertAfter > 0 {
				r.keepOrder(ctx, j.plan.RevertAfter, e, ordered)
			}
		} else {
			e.Restored, e.Result = true, ResultRestored
		}
	}
	return notice
}

// keepOrder leaves the order of a change that could not be restored for one more attempt. Its time counts from now, as
// that of a change that stands; where the order cannot move, the one ordered before the first command stays.
func (r *Runner) keepOrder(ctx context.Context, after time.Duration, e *Entry, ordered time.Time) {
	e.NotRestored, e.RevertAt = true, ordered
	if at := revertTime(r.Now(), after); r.OrderRevert(ctx, e.ID, at, false) == nil {
		e.RevertAt = at
	}
}

// notice is the Notice of the plan for the entry e of a change that stands.
func (p Plan) notice(e Entry) string {
	if e.Result != ResultApplied || p.Notice == nil {
		return ""
	}
	return p.Notice()
}

// verify runs the check of the plan and then moves the deadline, which counts from here. It returns the problem that
// keeps the change from standing, or "".
func (r *Runner) verify(ctx context.Context, plan Plan, e *Entry, scrub func(string) string) string {
	if plan.Check != nil {
		if err := plan.Check(ctx); err != nil {
			e.Check, e.CheckError = CheckFailed, scrub(err.Error())
			return "the check failed: " + e.CheckError
		}
		e.Check = CheckPassed
	}
	if plan.RevertAfter > 0 {
		now := r.Now().UTC()
		at := revertTime(now, plan.RevertAfter)
		if err := r.OrderRevert(ctx, e.ID, at, true); err != nil {
			return orderProblem + scrub(err.Error())
		}
		e.RevertAt, e.RevertOrderedAt = at, now
	}
	return ""
}
