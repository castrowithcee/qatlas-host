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
// on Proposals, invite, pair and remove on Control stations; nil for any other key.
func (m *Model) hostPageAction(id kittui.ActionID) func() tea.Cmd {
	switch {
	case m.sys.page == pageProposals:
		return m.hostProposalKey(id)
	case m.sys.page == pageStations && m.sys.stn.open != nil:
		if id == actRemove {
			return m.askStationPermOff
		}
	case m.sys.page == pageStations && id == actRemove:
		return m.askStationRemove
	case m.sys.page == pageStations && id == actAdd:
		return m.openStationInvite
	case m.sys.page == pageStations && id == actPair:
		return m.ctl.OpenPair
	case m.sys.page == pageStations && id == actStationRekey:
		return m.ctl.AskRekey
	case m.sys.page == pageStations && id == actStationAccess:
		return m.openStationAccess
	}
	return nil
}

// hostProposalKey approves or rejects on Host > Proposals: the ticked proposals, or else the one under the cursor.
func (m *Model) hostProposalKey(id kittui.ActionID) func() tea.Cmd {
	if act := m.tickedAction(id); act != nil {
		return act
	}
	switch id {
	case actApprove:
		return func() tea.Cmd { return m.askHostProposal(true) }
	case actReject:
		return m.askHostProposalReject
	}
	return nil
}
