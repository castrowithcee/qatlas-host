package station

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// overReasons are the reasons of a stack that goes back, by the state in which the handover ended on a host.
var overReasons = map[string]string{
	control.HandoverRejected: control.MoveReasonRejected, control.HandoverFailed: control.MoveReasonFailed,
	control.HandoverExpired: control.MoveReasonExpired, control.HandoverEnded: control.MoveReasonEnded,
}

// lead does the next step of the handover the stack has, or takes it back once there is a reason.
func (w *moveStep) lead(h *handover) {
	if w.transferring(h) {
		return
	}
	seen, err := h.look()
	v := seen.ControlHandover
	switch {
	case err != nil:
	case w.st.Returning && v.Source.State == control.HandoverNeedsAdmin:
		w.finish(control.MoveResultDecide, control.MoveReasonNotStarted, control.HandoverSource)
		return
	case w.st.Reason != "" && canGoBack(v):
		v, err = h.cancel()
	case v.Next == control.HandoverNextTransfer || steps(v.Next):
		v, err = h.proceed()
	}
	if err == nil {
		w.judge(h, v)
		return
	}
	if code, _ := codeOf(err); code == control.CodeNotFound { // neither host knows it
		w.forgotten(h, control.HandoverSource)
		return
	}
	w.silent(err)
}

// transferring reports whether the archive is on its way, and has the stack go back when a host ended that for good.
func (w *moveStep) transferring(h *handover) bool {
	r := w.s.transfers.get(h.key())
	switch {
	case r == nil:
	case !r.ended() && w.st.Reason == "":
		w.clear()
		w.st.Step, w.st.On = control.MoveStepTransfer, ""
		return true
	case r.ended() && slices.Contains([]string{control.CodeHandoverSpace, control.CodeHandoverChecksum, control.CodeInvalid}, r.refused):
		if w.st.Reason == "" {
			w.st.ReasonCode = r.refused
		}
		w.back(control.MoveReasonRefused, r.refusedBy)
	}
	return false
}

// canGoBack reports whether a cancel still changes something: not once the target imports the stack or has it, the source
// gives it back already, or nobody but an administrator knows where it is.
func canGoBack(v control.ControlHandover) bool {
	switch v.Target.State {
	case control.HandoverImporting, control.HandoverImported:
		return false
	}
	return !v.Moved() && v.Source.State != control.HandoverReturning && v.Next != control.HandoverNextDone && v.Next != control.HandoverNextDecide
}

// judge takes over how the handover stands after the step.
func (w *moveStep) judge(h *handover, v control.ControlHandover) {
	st := &w.st
	st.Fingerprint, st.SHA256, st.Size = cmp.Or(v.Fingerprint, st.Fingerprint), cmp.Or(v.SHA256, st.SHA256), cmp.Or(v.Size, st.Size)
	st.Proposed = st.Proposed || v.Source.State != "" && v.Source.State != control.HandoverUnknownToHost
	st.Returning = st.Returning || v.Source.State == control.HandoverReturning
	w.noteEnd(v)
	switch {
	case v.Moved():
		st.Kept = v.Source.State == control.HandoverKept
		w.finish(control.MoveResultMoved, "", "")
	case v.Next == control.HandoverNextDone:
		w.over(h, v)
	case v.Next == control.HandoverNextDecide:
		w.decide(h, v)
	case v.Next == control.HandoverNextRetry:
		side := v.Source
		if side.State != "" {
			side = v.Target
		}
		w.silent(control.NewError(side.Code, side.Message))
	default:
		w.open(h, v)
	}
}

// over is a handover that ended without the stack on the target.
func (w *moveStep) over(h *handover, v control.ControlHandover) {
	if !control.HandoverOver(v.Source.State) {
		w.forgotten(h, control.HandoverSource)
		return
	}
	w.finish(control.MoveResultStays, cmp.Or(w.st.Reason, control.MoveReasonEnded), w.st.ReasonOn)
}

// open is a handover that is not over, whose hosts both answered.
func (w *moveStep) open(h *handover, v control.ControlHandover) {
	switch {
	case v.Next == control.HandoverNextCancel && w.st.Reason == "":
		w.impossible(h, v)
	case v.Next == control.HandoverNextEnd && v.Source.State == control.HandoverNeedsAdmin && v.Code == "":
		w.finish(control.MoveResultDecide, control.MoveReasonHeldBack, control.HandoverSource)
	case v.Code == control.CodeCoupledRefused && w.held(troubleRefused, moveDoubt):
		w.refusedStep(v)
	case v.Code == control.CodeCoupledRefused:
		w.st.Code, w.st.Message = v.Code, v.Message
	case v.Code != "":
		w.silent(control.NewError(v.Code, v.Message))
	default:
		w.clear()
		w.place(v)
	}
}

// noteEnd notes why the stack goes back when the handover ended on a host. The target comes first: its end is the cause
// when both are over, unless it only was told to end.
func (w *moveStep) noteEnd(v control.ControlHandover) {
	if w.st.Reason != "" || v.Moved() {
		return
	}
	for _, told := range []bool{false, true} {
		for _, at := range sidesOf(v) {
			if control.HandoverOver(at.state) && (at.state == control.HandoverEnded) == told {
				w.back(overReasons[at.state], at.side)
				return
			}
		}
	}
}

type sideState struct{ side, state string }

func sidesOf(v control.ControlHandover) []sideState {
	return []sideState{{control.HandoverTarget, v.Target.State}, {control.HandoverSource, v.Source.State}}
}

// refusedStep ends a step a host refused for too long. The stack goes back, unless it is that which is refused, or the
// source does not take the receipt of the target: then nothing proves where the stack runs.
func (w *moveStep) refusedStep(v control.ControlHandover) {
	if v.Target.State == control.HandoverImported || w.st.Reason != "" {
		w.finish(control.MoveResultDecide, control.MoveReasonRefused, v.On)
	} else {
		w.back(control.MoveReasonRefused, v.On)
		w.clear()
	}
	w.st.ReasonCode = v.Code
}

// decide is a handover nobody but an administrator can end.
func (w *moveStep) decide(h *handover, v control.ControlHandover) {
	const missing = control.HandoverUnknownToHost
	switch {
	case v.Target.State == control.HandoverNeedsAdmin:
		w.finish(control.MoveResultDecide, control.MoveReasonImportBroke, control.HandoverTarget)
	case v.Target.State == missing:
		w.forgotten(h, control.HandoverTarget)
	case v.Source.State == missing:
		w.forgotten(h, control.HandoverSource)
	default:
		w.finish(control.MoveResultDecide, control.MoveReasonBoth, "")
	}
}

// impossible is a handover that cannot go on, so the stack goes back.
func (w *moveStep) impossible(h *handover, v control.ControlHandover) {
	for _, at := range sidesOf(v) {
		if at.state == control.HandoverUnknownToHost {
			if w.gone(h, at.side) {
				w.back(control.MoveReasonForgotten, at.side)
			}
			return
		}
	}
	w.back(control.MoveReasonMismatch, "")
}

// forgotten is a host that says it does not know the handover, when no other step is left. A source that never took the
// export has the stack as it was; in every other case it may be anywhere.
func (w *moveStep) forgotten(h *handover, side string) {
	if !w.gone(h, side) {
		return
	}
	if side == control.HandoverTarget && !w.st.Proposed {
		w.back(control.MoveReasonForgotten, side)
		return
	}
	if !w.st.Proposed {
		w.finish(control.MoveResultStays, cmp.Or(w.st.Reason, control.MoveReasonForgotten), w.st.ReasonOn)
		return
	}
	w.finish(control.MoveResultDecide, control.MoveReasonForgotten, side)
}

// gone reports whether the host on side really has no such handover. It says so as well while the deploy service of the
// engine does not answer, so that service has to answer another question first. Until then the stack waits.
func (w *moveStep) gone(h *handover, side string) bool {
	p, engine := h.target, h.args.TargetEngine
	if side == control.HandoverSource {
		p, engine = h.source, h.args.SourceEngine
	}
	got, err := w.s.Hosts.MovePreview(p, []control.StationMovePreviewArgs{{Engine: engine}}, false)
	if err == nil && len(got.Answers) == 1 && got.Answers[0] != nil {
		if _, err = h.ask(side, control.StationHandoverStatusCommand, h.call(side)); refusedWith(err) == control.CodeNotFound {
			return true
		}
	}
	if err == nil {
		err = control.NewError(control.CodeCoupledInvalid, "the deploy service of the engine "+engine+" does not answer there")
	}
	w.silent(h.wording(side, err, "the question"))
	return false
}

// place names the step the handover is in.
func (w *moveStep) place(v control.ControlHandover) {
	const a, b = control.HandoverSource, control.HandoverTarget
	set := func(step, on string) { w.st.Step, w.st.On = step, on }
	switch {
	case v.Transferring:
		set(control.MoveStepTransfer, "")
	case v.Source.State == control.HandoverRemoveProposed:
		set(control.MoveStepApproveRemoval, a)
	case v.Source.State == control.HandoverRemoving:
		set(control.MoveStepRemoval, a)
	case v.Target.State == control.HandoverImporting:
		set(control.MoveStepImport, b)
	case w.st.Reason != "" && v.Target.State != control.HandoverImported:
		set(control.MoveStepBack, cmp.Or(v.On, w.st.On))
	case v.Next == control.HandoverNextApprove && v.On == b:
		set(control.MoveStepApproveImport, b)
	case v.Next == control.HandoverNextApprove:
		set(control.MoveStepApproveExport, a)
	case v.Next == control.HandoverNextWait && v.On == a:
		set(control.MoveStepExport, a)
	}
}
