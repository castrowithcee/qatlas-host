package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// The limits of the wait for the runs of a commit. A run that has begun is waited for up to rolloutRunLimit;
// for one that has not begun, the service has this long after the commit to show a run or to say by a poll
// that it starts none. Tests shorten them.
var (
	rolloutPoll       = 2 * time.Second
	rolloutStartLimit = 5 * time.Minute
	rolloutRunLimit   = 6 * time.Hour
)

// failedAsks is how many asks in a row may fail before a stack is reported as unknown.
const failedAsks = 3

// runWaiter waits for the run of each stack of a committed group in one deploy service. A stack has its run when
// 'runs' lists one at the commit, or the one status showed active. It has none when the poll that came after the
// commit started none and the stack is neither active nor busy, which shows twice in a row because the poll
// writes its state before it starts the runs.
type runWaiter struct {
	ctx       context.Context
	ep        localipc.ServiceEndpoint
	folder    string // id of the source
	commit    string
	committed time.Time
	note      func(stack, run string)
}

// waiting is the state of the wait for one stack.
type waiting struct {
	rolloutRun
	done  bool
	seen  string // the run that status showed active
	quiet int    // consecutive readings that found a poll and no run
	fails int
}

func (w *runWaiter) wait(stacks []string) []rolloutRun {
	list := make([]*waiting, len(stacks))
	for i, s := range stacks {
		list[i] = &waiting{rolloutRun: rolloutRun{Stack: s}}
	}
	start := time.Now()
	for {
		var status control.StatusResult
		statusErr := w.ask(control.StatusCommand, nil, &status)
		open := 0
		for _, s := range list {
			if !s.done {
				w.check(s, status, statusErr, time.Since(start))
			}
			if !s.done {
				open++
			}
		}
		if open == 0 {
			break
		}
		select {
		case <-w.ctx.Done():
			return w.interrupted(list)
		case <-time.After(rolloutPoll):
		}
	}
	out := make([]rolloutRun, len(list))
	for i, s := range list {
		out[i] = s.rolloutRun
	}
	return out
}

func (w *runWaiter) interrupted(list []*waiting) []rolloutRun {
	out := make([]rolloutRun, len(list))
	for i, s := range list {
		if !s.done {
			s.Result, s.Reason = rolloutInterrupted, "interrupted while waiting for the run"
		}
		out[i] = s.rolloutRun
	}
	return out
}

func (w *runWaiter) ask(command string, args, result any) error {
	return callFor(w.ctx, 30*time.Second, w.ep, command, args, result)
}

// check reads the runs of one stack and settles it when its run ended or none will come.
func (w *runWaiter) check(s *waiting, status control.StatusResult, statusErr error, elapsed time.Duration) {
	var runs control.RunsResult
	err := w.ask(control.RunsCommand, control.RunsArgs{Stack: s.Stack}, &runs)
	if err == nil {
		err = statusErr
	}
	if err != nil {
		if s.fails++; s.fails >= failedAsks {
			w.settle(s, rolloutUnknown, "the deploy service could not be asked: "+rolloutErrorText(err), "")
		}
		return
	}
	s.fails = 0
	for _, r := range runs.Runs {
		if r.Commit == w.commit || s.seen != "" && r.ID == s.seen {
			w.settle(s, runResultText(r.Result), r.Error, r.ID)
			return
		}
	}
	st, src := stackOf(status, w.folder, s.Stack)
	if st != nil && (st.ActiveRun != "" || st.Busy != "") {
		w.running(s, st, elapsed)
		return
	}
	w.idle(s, st, src, elapsed)
}

// idle judges a stack without an active run and without a result: whether the poll after the commit started
// none for it, or the time for one to show is over.
func (w *runWaiter) idle(s *waiting, st *control.StackStatus, src *control.SourceStatus, elapsed time.Duration) {
	polled := src != nil && (src.Head == w.commit || src.LastPoll.After(w.committed))
	switch {
	case polled && s.seen != "":
		if s.quiet++; s.quiet >= 2 {
			w.settle(s, rolloutUnknown, "the run ended and left no result", s.seen)
		}
	case polled:
		if s.quiet++; s.quiet >= 2 {
			result, reason := noRun(st)
			if st == nil && src != nil && src.Held != nil {
				reason = "the stack is new and held back by a limit, so no run was started; " + decideHint
			}
			w.settle(s, result, reason, "")
		}
	case elapsed > rolloutStartLimit:
		w.settle(s, rolloutNoRun, fmt.Sprintf("no run showed within %s after the commit", rolloutStartLimit), "")
	}
}

// running notes the active run of a stack and gives up on one that lasts beyond the limit.
func (w *runWaiter) running(s *waiting, st *control.StackStatus, elapsed time.Duration) {
	s.quiet = 0
	if st.ActiveRun != "" && st.ActiveRun != s.seen {
		s.seen, s.Run = st.ActiveRun, st.ActiveRun
		w.note(s.Stack, s.seen)
	}
	if elapsed > rolloutRunLimit {
		w.settle(s, rolloutUnknown, fmt.Sprintf("the run did not end within %s", rolloutRunLimit), s.seen)
	}
}

func (w *runWaiter) settle(s *waiting, result, reason, run string) {
	s.done, s.Result, s.Reason = true, result, reason
	if run != "" {
		s.Run = run
	}
}

// stackOf finds a stack of the source in a status, and the source itself.
func stackOf(status control.StatusResult, source, name string) (*control.StackStatus, *control.SourceStatus) {
	var st *control.StackStatus
	var src *control.SourceStatus
	for i := range status.Engine.Stacks {
		if s := &status.Engine.Stacks[i]; s.Name == name && s.Source == source {
			st = s
		}
	}
	for i := range status.Engine.Sources {
		if status.Engine.Sources[i].ID == source {
			src = &status.Engine.Sources[i]
		}
	}
	return st, src
}

// runResultText names the result of a run for the output.
func runResultText(result string) string {
	switch result {
	case engine.ResultSucceeded:
		return rolloutSucceeded
	case engine.ResultRolledBack:
		return rolloutRolledBack
	case engine.ResultRollbackFailed:
		return rolloutRollbackFailed
	case engine.ResultNotReady:
		return rolloutNotReady
	case engine.ResultFailed:
		return rolloutFailed
	}
	return result
}

// noRun judges a stack the poll started no run for, from what the status shows of it. Without anything that holds
// the stack back the commit had nothing to deploy for it, such as a change of its settings alone.
func noRun(st *control.StackStatus) (result, reason string) {
	switch {
	case st == nil || st.Removed:
		return rolloutNoRun, "the stack is removed or not known to the deploy service, so no run was started"
	case st.Paused != nil:
		return rolloutNoRun, "the stack is paused after a failed rollback, so no run was started"
	case st.Stopped != nil:
		return rolloutNoRun, "the stack is stopped, so no run was started"
	case st.StoppedOutside.AsAWhole():
		return rolloutNoRun, "the stack is stopped outside qhost, so no run was started"
	}
	for _, f := range st.Findings {
		// These two are about the last run and hold no new one back.
		if f.Kind != engine.FindingTagRejected && f.Kind != engine.FindingContainerFailed {
			return rolloutNoRun, "no run was started: " + f.Kind + " " + f.Detail
		}
	}
	return rolloutSucceeded, "the commit changes nothing the stack deploys, so no run was started"
}
