package handover

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// ends are the states in which a handover ended without the stack on the target.
var ends = []string{control.HandoverRejected, control.HandoverFailed, control.HandoverExpired, control.HandoverEnded}

// transitions are the states each state goes on to, by side. A state without any is final.
var transitions = map[string]map[string][]string{
	control.HandoverTarget: {
		control.HandoverOpen:           {control.HandoverComplete, control.HandoverExpired, control.HandoverEnded},
		control.HandoverComplete:       {control.HandoverImportProposed, control.HandoverExpired, control.HandoverEnded},
		control.HandoverImportProposed: append([]string{control.HandoverImporting}, ends...),
		control.HandoverImporting:      {control.HandoverImported, control.HandoverFailed, control.HandoverImportProposed, control.HandoverNeedsAdmin},
		control.HandoverNeedsAdmin:     {control.HandoverImported, control.HandoverFailed},
		control.HandoverImported:       {},
		control.HandoverRejected:       {}, control.HandoverFailed: {}, control.HandoverExpired: {}, control.HandoverEnded: {},
	},
	control.HandoverSource: {
		control.HandoverExportProposed: append([]string{control.HandoverExporting}, ends...),
		control.HandoverExporting: {control.HandoverReady, control.HandoverExportProposed, control.HandoverReturning, control.HandoverFailed,
			control.HandoverExpired, control.HandoverEnded},
		control.HandoverReady: {control.HandoverDelivered, control.HandoverReturning, control.HandoverExpired, control.HandoverEnded},
		control.HandoverDelivered: {control.HandoverRemoveProposed, control.HandoverKept, control.HandoverReturning, control.HandoverNeedsAdmin,
			control.HandoverEnded},
		control.HandoverNeedsAdmin:     {control.HandoverRemoveProposed, control.HandoverKept, control.HandoverReturning, control.HandoverEnded},
		control.HandoverReturning:      {control.HandoverFailed, control.HandoverExpired, control.HandoverEnded, control.HandoverNeedsAdmin},
		control.HandoverRemoveProposed: {control.HandoverRemoving, control.HandoverKept},
		control.HandoverRemoving:       {control.HandoverRemoved, control.HandoverKept, control.HandoverRemoveProposed},
		control.HandoverRemoved:        {}, control.HandoverKept: {},
		control.HandoverRejected: {}, control.HandoverFailed: {}, control.HandoverExpired: {}, control.HandoverEnded: {},
	},
}

// proposed are the states that wait for the decision on a proposal, with the kind of it.
var proposed = map[string]string{
	control.HandoverExportProposed: control.ProposalKindStackHandoverExport,
	control.HandoverImportProposed: control.ProposalKindStackHandoverImport,
	control.HandoverRemoveProposed: control.ProposalKindStackHandoverRemove,
}

// working are the states in which root works on the host, by the state the work began in.
var working = map[string]string{
	control.HandoverExportProposed: control.HandoverExporting,
	control.HandoverImportProposed: control.HandoverImporting,
	control.HandoverRemoveProposed: control.HandoverRemoving,
}

// archived are the states that have a use for the archive and the private key.
var archived = []string{control.HandoverOpen, control.HandoverComplete, control.HandoverImportProposed, control.HandoverImporting,
	control.HandoverExporting, control.HandoverReady, control.HandoverDelivered}

func hasArchive(state string) bool { return slices.Contains(archived, state) }

func (r *record) allows(to string) bool { return slices.Contains(transitions[r.Side][r.State], to) }

func (r *record) final() bool { return len(transitions[r.Side][r.State]) == 0 }

// active reports whether the handover counts against maxActive.
func (r *record) active() bool { return !r.final() && r.State != control.HandoverNeedsAdmin }
