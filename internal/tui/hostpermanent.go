package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// offerPermanent asks a second time after a refusal that the option permanent lifts, with the warning that the
// change cannot be undone; yes runs the same change with permanent. It reports whether the question is open. A
// change taken from a proposal never gets the option, and one asked with it is not asked again.
func (m *Model) offerPermanent(a hostAsk, r hostReport) bool {
	if r.Result != hostchange.ResultRefused || r.Override != hostchange.OptionPermanent || a.apply != nil ||
		slices.Contains(a.args, hostchange.OptionPermanent) {
		return false
	}
	a.args = append(slices.Clone(a.args), hostchange.OptionPermanent)
	p, refusal := m.planHost(a)
	if refusal != "" {
		return false
	}
	t := m.text
	m.askChange(t.Lookup(textPermanentQuestion, r.Error), t.Lookup(textPermanentWarning), true, true, nil, p.commands,
		func() tea.Cmd { return m.runHostChange(a) }, a.wipe)
	return m.modal != nil
}
