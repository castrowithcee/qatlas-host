package service

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// runSteps runs the planned steps of the stack name and writes their outcome to item; ran is false when the engine refused
// the stack. The error is that of an order that ended before the first step.
func (s *updatesService) runSteps(ctx context.Context, name string, plan []engine.VersionStep, item *control.StackUpdateRun) (ran bool, err error) {
	steps, err := s.eng.Update(ctx, name, plan)
	if err != nil {
		var ce *control.Error
		if !errors.As(updateAnswer(ctx, err), &ce) {
			ce = control.NewError(control.CodeInternal, "the update could not be started")
		}
		item.Error = ce.Message
		return false, nil
	}
	if i := unbegun(steps); i >= 0 && !engine.OrderStands(ctx) {
		if i == 0 { // an order names one stack, so nothing at all began
			return false, runsAnswer(engine.ErrOrderEnded)
		}
		steps[i].Error = wayRightEnded
	}
	for _, st := range steps {
		item.Steps = append(item.Steps, control.UpdateStepInfo{
			Variable: printable(st.Names()), From: printable(st.From), To: printable(st.To), Run: printable(st.Run),
			Commit: printable(st.Commit), Result: printable(st.Result), Error: printable(st.Error),
		})
	}
	return true, nil
}

// unbegun returns the index of the step that did not begin though all before it succeeded; -1 for none.
func unbegun(steps []engine.StepResult) int {
	i := slices.IndexFunc(steps, func(st engine.StepResult) bool { return st.Result != engine.ResultSucceeded })
	if i >= 0 && (steps[i].Result != "" || steps[i].Error != "") {
		return -1
	}
	return i
}
