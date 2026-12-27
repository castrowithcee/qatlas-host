package station

import (
	"cmp"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// begin gives the stack its handover. A stack whose move check stands against it stays, since its export could not be
// approved. The source is asked first, so the time of a handover does not run while that host is away.
func (w *moveStep) begin(h *handover) {
	if w.st.Tries > 0 && w.now.Before(w.st.Since.Add(openingWait)) {
		return
	}
	w.st.Step, w.st.On = control.MoveStepCheck, control.HandoverSource
	if !w.checked(h) {
		return
	}
	w.st.Step, w.st.On = control.MoveStepStart, ""
	open, err := h.open(w.st.Stack)
	if err != nil {
		w.notOpened(h, err)
		return
	}
	if err := w.claim(h); err != nil {
		// The source knows nothing of it, so the target forgets it. Else it expires there without an effect.
		_ = h.end(control.HandoverTarget, "")
		if !errors.Is(err, errTaken) {
			w.st.Code, w.st.Message = codeOf(w.s.moveError(err))
		}
		return
	}
	h.log("start", nil)
	w.propose(h, open.Recipient)
}

// checked asks the source for the move check of the stack and reports whether it may go on.
func (w *moveStep) checked(h *handover) bool {
	got, err := w.s.Hosts.MovePreview(h.source, []control.StationMovePreviewArgs{{Engine: w.st.SourceEngine, Stack: w.st.Stack}}, false)
	switch {
	case err != nil:
		w.silent(h.wording(control.HandoverSource, err, "the move check"))
		return false
	case got.Old || len(got.Answers) != 1:
		w.finish(control.MoveResultStays, control.MoveReasonRefused, control.HandoverSource)
		w.st.ReasonCode = control.CodeCoupledUnsupported
		return false
	case got.Answers[0] == nil:
		w.refused(got.Codes[0], control.HandoverSource, got.Codes[0] != control.CodeNoSuchStack)
		return false
	}
	data := got.Answers[0].Stack
	w.st.Ports = nil
	for _, p := range data.Ports {
		if !p.Loopback && len(w.st.Ports) < maxTodoPorts {
			w.st.Ports = append(w.st.Ports, p)
		}
	}
	w.st.Blocks = slices.Clone(data.Blocks)
	passing := !slices.ContainsFunc(data.Blocks, func(code string) bool { return code != control.StackMoveRunActive })
	for _, u := range data.Unchecked {
		if u.Blocker {
			w.st.Blocks = append(w.st.Blocks, u.What)
		}
	}
	if len(w.st.Blocks) == 0 {
		return true
	}
	if !passing || w.held(troubleBlocked, moveDoubt) {
		w.finish(control.MoveResultStays, control.MoveReasonBlocked, control.HandoverSource)
	}
	w.st.Code, w.st.Message = "", ""
	return false
}

// refused ends the stack, for which nothing happened yet, because the host on side refused with code. One that may pass
// has a while to do so.
func (w *moveStep) refused(code, side string, mayPass bool) {
	if mayPass && !w.held(troubleRefused, moveDoubt) {
		w.st.Code, w.st.Message = control.CodeCoupledRefused, "the host refused with "+code
		return
	}
	w.finish(control.MoveResultStays, control.MoveReasonRefused, side)
	w.st.ReasonCode = code
}

// notOpened is a new handover the target gave no id for.
func (w *moveStep) notOpened(h *handover, err error) {
	switch code := refusedCode(err); {
	case unclear(err):
		w.st.Trouble, w.st.Since, w.st.Tries = troubleUnclear, w.now, w.st.Tries+1
		if w.st.Tries >= maxOpenings {
			w.finish(control.MoveResultStays, control.MoveReasonNoAnswer, control.HandoverTarget)
			return
		}
		w.st.Code, w.st.Message = codeOf(h.wording(control.HandoverTarget, err, openingWhat))
	case code != "":
		w.refused(code, control.HandoverTarget, code == control.CodeNotFound)
	default:
		w.silent(h.wording(control.HandoverTarget, err, openingWhat))
	}
}

// refusedCode is refusedWith, with a code also for a host that does not know the question.
func refusedCode(err error) string {
	var e *stationquery.ProposalError
	if errors.As(err, &e) && e.Reason == stationquery.ReasonUnsupported {
		return control.CodeCoupledUnsupported
	}
	return refusedWith(err)
}

// claim keeps the id of the new handover before the source learns of it, so a stack has one at most: whoever comes second
// finds the first. A crash before it leaves only a handover on the target that has no source.
func (w *moveStep) claim(h *handover) error {
	w.clear()
	w.st.Handover, w.st.Changed = h.args.ID, w.now
	m, err := pairings.ChangeMove(w.s.Hosts.Files, w.move.ID, func(m *pairings.Move) error {
		cur := &m.Stacks[w.index]
		if cur.Result != "" || cur.Handover != "" {
			return errTaken
		}
		*cur = w.st
		return nil
	})
	if err != nil {
		w.st = w.move.Stacks[w.index]
		return err
	}
	w.move = m
	return nil
}

// resume goes on with a handover of which it is not known whether the source has the proposal of the export.
func (w *moveStep) resume(h *handover) {
	open, err := h.ask(control.HandoverTarget, control.StationHandoverStatusCommand, h.call(control.HandoverTarget))
	switch {
	case refusedWith(err) == control.CodeNotFound:
		w.forgotten(h, control.HandoverTarget)
	case err != nil:
		w.silent(h.wording(control.HandoverTarget, err, "the question"))
	case open.State != control.HandoverOpen:
		w.back(cmp.Or(overReasons[open.State], control.MoveReasonMismatch), control.HandoverTarget)
	default:
		w.propose(h, open.Recipient)
	}
}

// propose proposes the export for the handover the stack has. Asked again, the source only tells how it stands.
func (w *moveStep) propose(h *handover, recipient string) {
	err := h.export(w.st.Stack, recipient)
	switch code := refusedCode(err); {
	case err == nil:
		w.clear()
		w.st.Proposed, w.st.Step, w.st.On = true, control.MoveStepApproveExport, control.HandoverSource
		w.st.Fingerprint = control.HandoverFingerprint(recipient)
	case code == control.CodeHandoverState: // it has this handover for another key
		w.back(control.MoveReasonMismatch, control.HandoverSource)
	case code == "", code == control.CodeNoSuchStack, code == control.CodeNotFound:
		// The stack was there a moment ago, so the deploy service of its engine does not answer.
		w.silent(h.wording(control.HandoverSource, err, exportWhat))
	default:
		_ = h.end(control.HandoverTarget, "")
		if code == control.CodeBusy {
			w.finish(control.MoveResultDecide, control.MoveReasonOtherHandover, control.HandoverSource)
			return
		}
		w.refused(code, control.HandoverSource, false)
	}
}

// back has the stack go back from now on, for the first reason there is.
func (w *moveStep) back(reason, on string) {
	if w.st.Reason == "" {
		w.st.Reason, w.st.ReasonOn = reason, on
	}
	w.st.Step, w.st.On = control.MoveStepBack, ""
}
