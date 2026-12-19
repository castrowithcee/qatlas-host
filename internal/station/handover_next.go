package station

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// next tells what a handover needs whose sides have the states source and target, empty for a host that gave no answer,
// and on which side. The rule behind it: the source ends, and so may start the stack again, only once the target is over
// for good, and no import is proposed while the source could start the stack by itself.
func next(source, target string) (what, on string) {
	const a, b = control.HandoverSource, control.HandoverTarget
	switch source {
	case control.HandoverRemoved, control.HandoverKept:
		return control.HandoverNextDone, ""
	case control.HandoverRemoveProposed:
		return control.HandoverNextApprove, a
	case control.HandoverRemoving:
		return control.HandoverNextWait, a
	}
	if source == "" || target == "" {
		return control.HandoverNextRetry, ""
	}
	// free says that the stack may run on the source again.
	free := control.HandoverOver(source) || source == control.HandoverReturning
	switch {
	case target == control.HandoverImported && (source == control.HandoverDelivered || source == control.HandoverNeedsAdmin):
		return control.HandoverNextProposeRemove, a
	case target == control.HandoverImported:
		return control.HandoverNextDecide, a
	case target == control.HandoverImporting && !free:
		return control.HandoverNextWait, b
	case target == control.HandoverImporting, target == control.HandoverNeedsAdmin:
		return control.HandoverNextDecide, b
	case control.HandoverOver(target), target == control.HandoverUnknownToHost:
		return nextAfterTarget(source, target)
	}
	return nextBeforeImport(source, target, free)
}

// nextAfterTarget is next for a target that is over or does not know the handover.
func nextAfterTarget(source, target string) (what, on string) {
	switch {
	case source == control.HandoverReturning:
		return control.HandoverNextWait, control.HandoverSource
	case control.HandoverOver(source), source == control.HandoverUnknownToHost:
		return control.HandoverNextDone, ""
	case control.HandoverOver(target):
		return control.HandoverNextEnd, control.HandoverSource
	case neverDelivered(source):
		return control.HandoverNextCancel, ""
	}
	return control.HandoverNextDecide, control.HandoverSource
}

// nextBeforeImport is next for a target that is open, has the archive or proposed the import.
func nextBeforeImport(source, target string, free bool) (what, on string) {
	switch {
	case source == control.HandoverUnknownToHost:
		return control.HandoverNextCancel, ""
	case free:
	case source == control.HandoverExportProposed:
		return control.HandoverNextApprove, control.HandoverSource
	case source == control.HandoverExporting:
		return control.HandoverNextWait, control.HandoverSource
	case target == control.HandoverOpen && (source == control.HandoverReady || source == control.HandoverDelivered):
		return control.HandoverNextTransfer, ""
	case target == control.HandoverComplete && source == control.HandoverDelivered:
		return control.HandoverNextProposeImport, control.HandoverTarget
	case target == control.HandoverImportProposed && source == control.HandoverDelivered:
		return control.HandoverNextApprove, control.HandoverTarget
	}
	// Neither an archive nor the proposal is of use any more, and the import must become impossible first.
	return control.HandoverNextEnd, control.HandoverTarget
}

// neverDelivered reports whether the source never gave the whole archive out, so no target can have the stack.
func neverDelivered(source string) bool {
	switch source {
	case control.HandoverExportProposed, control.HandoverExporting, control.HandoverReady:
		return true
	}
	return false
}

// handoverReason says in words why h needs what it needs next, empty when that says enough.
func handoverReason(h control.ControlHandover) string {
	from, to := h.Source.Host, h.Target.Host
	switch h.Next {
	case control.HandoverNextDone:
		return doneReason(h)
	case control.HandoverNextEnd, control.HandoverNextWait:
		if h.On == control.HandoverTarget && h.Next == control.HandoverNextEnd || h.Source.State == control.HandoverReturning {
			if why := overReason(h.Source.State, from); why != "" {
				return why
			}
		}
		return overReason(h.Target.State, to)
	case control.HandoverNextRetry:
		return "a host gave no answer, so nothing was done"
	case control.HandoverNextCancel:
		if h.Source.State == control.HandoverUnknownToHost {
			return from + " does not know the handover, or its deploy service does not answer"
		}
		return to + " does not know the handover, or its deploy service does not answer"
	case control.HandoverNextDecide:
		return decideReason(h)
	}
	return ""
}

func overReason(state, host string) string {
	switch state {
	case control.HandoverRejected:
		return "an administrator of " + host + " rejected the proposal"
	case control.HandoverFailed:
		return "the work on " + host + " failed; 'qhost stack handover list' there says why"
	case control.HandoverExpired:
		return "the handover expired on " + host
	case control.HandoverEnded:
		return "the handover was ended on " + host
	}
	return ""
}

func doneReason(h control.ControlHandover) string {
	switch {
	case h.Source.State == control.HandoverRemoved:
		return "the stack runs on " + h.Target.Host + " and was removed from " + h.Source.Host
	case h.Source.State == control.HandoverKept:
		return "the stack runs on " + h.Target.Host + " and stays on " + h.Source.Host + ", stopped"
	}
	for _, side := range []control.ControlHandoverSide{h.Target, h.Source} {
		if side.State != control.HandoverEnded {
			if why := overReason(side.State, side.Host); why != "" {
				return why
			}
		}
	}
	return overReason(control.HandoverEnded, h.Source.Host)
}

func decideReason(h control.ControlHandover) string {
	from, to := h.Source.Host, h.Target.Host
	switch {
	case h.Target.State == control.HandoverNeedsAdmin:
		return "an import broke off on " + to + " and nobody knows whether the stack runs there"
	case h.Target.State == control.HandoverUnknownToHost:
		return to + " had the whole archive and does not know the handover any more, so " + from + " does not start the stack by itself"
	case h.Source.State == control.HandoverUnknownToHost:
		return "the stack runs on " + to + ", and " + from + " does not know the handover any more, so the stack is not removed there"
	}
	return "the stack may run on both hosts: " + to + " imported it, and " + from + " does not hold it back any more"
}
