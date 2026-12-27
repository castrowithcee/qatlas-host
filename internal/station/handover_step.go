package station

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxHandoverLooks bounds the looks of one step: one for the step itself, one for each side that ends after it and one at
// the end.
const maxHandoverLooks = 4

// ShowHandover only reads how a handover stands.
func (s *Station) ShowHandover(a control.ControlHandoverArgs, named func(id string)) (control.ControlHandover, error) {
	h, err := s.known(a, named)
	if err != nil {
		return control.ControlHandover{}, err
	}
	if t := s.transfers.get(h.key()); t != nil && !t.ended() {
		return t.stand(), nil
	}
	v, err := h.look()
	if err != nil {
		return control.ControlHandover{}, err
	}
	h.broughtBack(&v)
	return v.ControlHandover, nil
}

// ContinueHandover does the one step the states of both hosts allow now and answers how the handover stands after it. It
// can be repeated at any time, since it starts from what the hosts say and every question it asks is one that may be asked
// twice. Only the ends of a failed handover follow each other in one call: the target first, then the source.
func (s *Station) ContinueHandover(a control.ControlHandoverArgs, named func(id string)) (control.ControlHandover, error) {
	h, err := s.known(a, named)
	if err != nil {
		return control.ControlHandover{}, err
	}
	return h.proceed()
}

// proceed is ContinueHandover for h.
func (h *handover) proceed() (control.ControlHandover, error) {
	if t := h.s.transfers.get(h.key()); t != nil && !t.ended() {
		return t.stand(), nil
	}
	var failed error
	done := map[string]bool{}
	for range maxHandoverLooks {
		v, err := h.look()
		if err != nil {
			return control.ControlHandover{}, err
		}
		step := v.Next + " " + v.On
		if v.Next == control.HandoverNextTransfer && len(done) == 0 {
			return h.transfer(v), nil
		}
		if len(done) > 0 && v.Next != control.HandoverNextEnd || done[step] || !steps(v.Next) {
			return h.after(v, done, failed), nil
		}
		done[step] = true
		failed = h.act(v)
		h.log(step, failed)
	}
	v, err := h.look()
	return h.after(v, done, failed), err
}

func steps(next string) bool {
	return next == control.HandoverNextProposeImport || next == control.HandoverNextProposeRemove || next == control.HandoverNextEnd
}

// after is v after the steps done, the last of which ended with failed. A source that ends only once its export did has
// taken the question already.
func (h *handover) after(v view, done map[string]bool, failed error) control.ControlHandover {
	if v.Next == control.HandoverNextEnd && v.On == control.HandoverSource && v.Source.State == control.HandoverExporting && done[v.Next+" "+v.On] && failed == nil {
		v.Next = control.HandoverNextWait
	}
	switch {
	case failed == nil, unclearAnswer(failed) && !done[v.Next+" "+v.On]:
		// Nothing went wrong, or only the answer was lost and the states show that the step was taken.
	case v.Next == control.HandoverNextDone:
		_, why := codeOf(failed)
		v.Reason += "; " + why
	default:
		v.fail(failed)
	}
	return v.ControlHandover
}

func unclearAnswer(err error) bool {
	code, _ := codeOf(err)
	return code == control.CodeCoupledUnclear
}

// act does the step v names and returns the error in the words of this station. The answer does not matter: the next look
// shows what came of it, also when it was lost.
func (h *handover) act(v view) error {
	var err error
	what := "the question"
	switch v.Next {
	case control.HandoverNextProposeImport:
		what = "the proposal of the import"
		_, err = h.ask(control.HandoverTarget, control.StationHandoverImportCommand, h.call(control.HandoverTarget))
	case control.HandoverNextProposeRemove:
		what = "the proposal of the removal"
		_, err = h.ask(control.HandoverSource, control.StationHandoverRemoveCommand,
			control.StationHandoverRemoveArgs{ID: h.args.ID, Engine: h.args.SourceEngine, Receipt: v.receipt})
	case control.HandoverNextEnd:
		return h.end(v.On, v.proof)
	}
	side := v.On
	return h.wording(side, err, what)
}

// end ends the handover on side. Whoever calls it for the source knows that the target cannot have the stack. proof is the
// one of the target; only the source gets it, and without it the source does not start the stack by itself.
func (h *handover) end(side, proof string) error {
	call := control.StationHandoverEndArgs{ID: h.args.ID, Engine: h.args.TargetEngine}
	if side == control.HandoverSource {
		call.Engine, call.Proof = h.args.SourceEngine, proof
	}
	_, err := h.ask(side, control.StationHandoverEndCommand, call)
	return h.wording(side, err, "the end of the handover")
}

// CancelHandover ends a handover, the target first. The source ends only when the target is over for good, or when it never
// gave the whole archive out: in every other case the stack may run on the target, and the source would start it again.
func (s *Station) CancelHandover(a control.ControlHandoverArgs, named func(id string)) (control.ControlHandover, error) {
	h, err := s.known(a, named)
	if err != nil {
		return control.ControlHandover{}, err
	}
	return h.cancel()
}

// cancel is CancelHandover for h.
func (h *handover) cancel() (control.ControlHandover, error) {
	h.s.transfers.stop(h.key())
	v, err := h.look()
	if err != nil {
		return control.ControlHandover{}, err
	}
	var failed error
	done := map[string]bool{}
	if st := v.Target.State; st != "" && st != control.HandoverUnknownToHost && !control.HandoverOver(st) {
		failed = h.end(control.HandoverTarget, "")
		h.log("cancel target", failed)
		if v, err = h.look(); err != nil {
			return control.ControlHandover{}, err
		}
	}
	if sourceMayEnd(v.Source.State, v.Target.State) {
		failed = h.end(control.HandoverSource, v.proof)
		h.log("cancel source", failed)
		done[control.HandoverNextEnd+" "+control.HandoverSource] = true
		if v, err = h.look(); err != nil {
			return control.ControlHandover{}, err
		}
	}
	if over := control.HandoverOver; v.Moved() || over(v.Target.State) || over(v.Source.State) || v.Source.State == control.HandoverReturning {
		return h.after(v, done, failed), nil
	}
	if failed == nil {
		failed = control.NewError(control.CodeHandoverState, v.Source.Host+" was not told to end the handover, since the stack may run on "+v.Target.Host+" and would run on both hosts")
	}
	v.fail(failed)
	return v.ControlHandover, nil
}

// sourceMayEnd reports whether the source may end, and so start the stack again, with these states.
func sourceMayEnd(source, target string) bool {
	switch source {
	case control.HandoverExportProposed, control.HandoverExporting, control.HandoverReady, control.HandoverDelivered, control.HandoverNeedsAdmin:
		return control.HandoverOver(target) || neverDelivered(source) && (target == "" || target == control.HandoverUnknownToHost)
	}
	return false
}
