package cli

import (
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// hostChangeKind reports whether a proposal of kind holds a control.ProposalHostChange, which 'host apply' applies.
func hostChangeKind(kind string) bool {
	return kind == control.ProposalKindHostChange || kind == control.ProposalKindStationDevice
}

// checkHostProposal checks the content of the proposal res again by the rules of its kind and returns its keys in
// canonical form. Another device of a control station gets access, so its fingerprint must cover the very content read
// here: the one a person reviewed elsewhere was worked out by the host service, which root does not take at its word.
func checkHostProposal(check hostproposal.Checker, res control.ProposalShowResult, c control.ProposalHostChange) ([]string, error) {
	if res.Kind != control.ProposalKindStationDevice {
		return check.Check(c.Action, c.Args, c.Keys)
	}
	if !proposals.Bound(res) {
		return nil, errors.New("its fingerprint does not belong to its content")
	}
	_, err := check.CheckDevice(res.Station, c.Action, c.Args, c.Keys)
	return nil, err
}

// deviceProposalFields name the device a proposal of ProposalKindStationDevice gives access; empty for every other kind.
func deviceProposalFields(format output.Format, kind string, args []string) []output.Field {
	if kind != control.ProposalKindStationDevice {
		return nil
	}
	a, err := hostchange.ParseAdmission(args)
	if err != nil {
		return nil
	}
	return []output.Field{
		{Name: "warning", Value: "approving this gives another device access to this host; compare the fingerprint with the one the new device shows"},
		{Name: "device", Value: text(format, a.ID)},
		{Name: "device_fingerprint", Value: text(format, a.Fingerprint())},
		{Name: "device_role", Value: text(format, a.Role)},
		{Name: "device_proposed_by", Value: text(format, a.By)},
		{Name: "device_keeps_backup_keys", Value: a.Recipient != ""},
	}
}
