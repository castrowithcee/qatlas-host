package tui

import (
	"errors"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// A control station proposes another device of its own. Approving gives that device access to the host, so the proposal
// names the device and its key in red, takes no tick and is applied like a change of the host, one at a time.

// aloneKinds are the kinds that are only decided one at a time: what a tick and what a batch answers for them.
var aloneKinds = map[string]struct{ tick, batch kittui.TextID }{
	control.ProposalKindStationDevice:  {textDeviceAlone, textBatchDevice},
	control.ProposalKindStationProfile: {textOfferAlone, textBatchOffer},
}

// isHostChangeKind says the proposal holds one action of the host administration, which `host apply --proposal` applies.
func isHostChangeKind(kind string) bool {
	return kind == control.ProposalKindHostChange || kind == control.ProposalKindStationDevice
}

// checkHostContent checks the content c of the proposal res by the rules of its kind and returns its keys in canonical
// form. The fingerprint of a device proposal must cover the content shown here, because the approval is bound to it.
func checkHostContent(check hostproposal.Checker, res control.ProposalShowResult, c control.ProposalHostChange) ([]string, error) {
	if res.Kind != control.ProposalKindStationDevice {
		return check.Check(c.Action, c.Args, c.Keys)
	}
	if !proposals.Bound(res) {
		return nil, errors.New("its fingerprint does not belong to its content")
	}
	_, err := check.CheckDevice(res.Station, c.Action, c.Args, c.Keys)
	return nil, err
}

// deviceFields name the device a change gives access; empty for any other change.
func (m *Model) deviceFields(c control.ProposalHostChange) []field {
	if c.Action != hostchange.ActionControlAdmit {
		return nil
	}
	a, err := hostchange.ParseAdmission(c.Args)
	if err != nil {
		return nil
	}
	t := m.text
	keys := t.Lookup(textDeviceKeysNone)
	if a.Recipient != "" {
		keys = t.Lookup(textDeviceKeysFor, a.Recipient)
	}
	return []field{
		{t.Lookup(textDeviceName), a.ID, kittui.StyleText},
		{t.Lookup(textDeviceFingerprint), a.Fingerprint(), kittui.StyleText},
		{t.Lookup(textDeviceRole), a.Role, kittui.StyleText},
		{t.Lookup(textDeviceBy), a.By, kittui.StyleText},
		{t.Lookup(textDeviceKeys), keys, kittui.StyleText},
	}
}

// deviceLines are deviceFields for the view, after a blank line.
func (m *Model) deviceLines(c control.ProposalHostChange, width int) []string {
	fields := m.deviceFields(c)
	if len(fields) == 0 {
		return nil
	}
	return append([]string{""}, m.fieldLines(fields, width)...)
}

// deviceLead are deviceFields in front of the commands of the question.
func (m *Model) deviceLead(c control.ProposalHostChange) []kittui.DialogLine {
	var lead []kittui.DialogLine
	for _, f := range m.deviceFields(c) {
		lead = append(lead, kittui.DialogLine{Text: f.label + ": " + f.value})
	}
	return lead
}

// deviceRisk is the warning of a change that gives a device access.
func (m *Model) deviceRisk(args []string) string {
	a, err := hostchange.ParseAdmission(args)
	if err != nil {
		return ""
	}
	return m.text.Lookup(textDeviceRisk, a.ID, a.Role, a.By, a.Fingerprint())
}
