package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// runningObserve is the observation of a stack that still runs: its time has not ended and it is the one of the
// deployed commit. Nil when none is.
func runningObserve(s engine.StackState, now time.Time) *control.ObserveInfo {
	if o := s.Observe; o != nil && now.Before(o.Until) && o.Commit == s.Deployed {
		return &control.ObserveInfo{Commit: printable(o.Commit), Until: o.Until}
	}
	return nil
}

// observeNotice is the warning for an action on a stack, read before the action runs because a run ends the
// observation. It is empty when no observation runs or the state cannot be read.
func (s *sourceSet) observeNotice(stack, action string) string {
	snap, err := s.Snapshot()
	if err != nil {
		return ""
	}
	return control.ObserveNotice(action, runningObserve(snap.State.Stacks[stack], time.Now()))
}

// noticed runs a handler of a stack command and adds the observation notice to its result. The notice is read
// before the handler runs because a run ends the observation. A failed command and unchanged settings (nothing
// committed, so nothing ends the observation) carry none.
func noticed(eng *sourceSet, action string, h control.Handler) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a struct {
			Stack string `json:"stack"`
		}
		_ = json.Unmarshal(raw, &a)
		notice := eng.observeNotice(a.Stack, action)
		res, err := h(ctx, raw)
		if err != nil || notice == "" {
			return res, err
		}
		switch r := res.(type) {
		case control.StackActionResult:
			r.Notice = notice
			return r, nil
		case control.DeployResult:
			r.Notice = notice
			return r, nil
		case control.BackupRestoreResult:
			r.Notice = notice
			return r, nil
		case control.ReturnRunResult:
			r.Notice = notice
			return r, nil
		case control.StackSettingsSetResult:
			if r.Commit != "" {
				r.Notice = notice
			}
			return r, nil
		}
		return res, nil
	}
}
