package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// shown is the list of the page, nil before the proposals were read.
func (p *hostProposalPage) shown() *kittui.List {
	if !p.read {
		return nil
	}
	return p.list
}

// showHostProposals reads the proposals when the page opens for the first time and after a change from here.
func (m *Model) showHostProposals() tea.Cmd {
	if p := &m.sys.prop; !p.read || p.stale {
		return m.readHostProposals()
	}
	return nil
}

// hostPageAction is the action of a key on the pages that list what the host service reports: approve and reject
// on Proposals, remove on Control stations, restart on Updates; nil for any other key.
func (m *Model) hostPageAction(id kittui.ActionID) func() tea.Cmd {
	switch {
	case m.sys.page == pageProposals && id == actApprove:
		return func() tea.Cmd { return m.askHostProposal(true) }
	case m.sys.page == pageProposals && id == actReject:
		return m.askHostProposalReject
	case m.sys.page == pageStations && id == actRemove:
		return m.askStationRemove
	case m.sys.page == pageUpdates:
		return m.updatesAction(id)
	}
	return nil
}

// hostPage is whether the keys of the page go to hostPageAction.
func (p systemPage) hostPage() bool {
	return p == pageProposals || p == pageStations || p == pageUpdates
}
