package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The Firewall tab has two sections on the third level of the navigation: what the firewall is and which ports it
// lets through, and the addresses that fail2ban and CrowdSec block. Both stand
// in the sidebar under Firewall.

const (
	fwSecRules kittui.NavSectionID = "rules"
	fwSecBans  kittui.NavSectionID = "bans"
)

// fwSections are the sections of the Firewall tab.
func fwSections() []kittui.NavSection {
	return []kittui.NavSection{{ID: fwSecRules, Title: textFwSecRules}, {ID: fwSecBans, Title: textFwSecBans}}
}

// fwSectionsShown says that the Firewall page with its sections is shown.
func (m *Model) fwSectionsShown() bool { return m.area == areaSecurity && m.sec.page == secFirewall }

// bansShown says that the section of the blocked addresses is shown.
func (m *Model) bansShown() bool { return m.fwSectionsShown() && m.sec.fwSec == fwSecBans }

// fwActiveSection is the section of the Firewall tab shown; the first until another is chosen.
func (m *Model) fwActiveSection() kittui.NavSectionID {
	if m.sec.fwSec == fwSecBans {
		return fwSecBans
	}
	return fwSecRules
}

// selectFwSection shows a section of the Firewall tab and gives the focus to the sidebar. Unsaved changes of
// the form shown are asked about first.
func (m *Model) selectFwSection(id kittui.NavSectionID) tea.Cmd {
	if !slices.ContainsFunc(fwSections(), func(s kittui.NavSection) bool { return s.ID == id }) {
		return nil
	}
	return m.leaveForm(func() tea.Cmd {
		m.dropForm()
		m.sec.fwSec = id
		m.setZone(kittui.ZoneSidebar)
		return m.showFirewall()
	})
}

// showBansList opens the Firewall tab on the blocked addresses, with the focus in the list: the way from the number
// of bans on the Assessment.
func (m *Model) showBansList() tea.Cmd {
	m.sec.fwSec = fwSecBans
	cmd := m.openTab(areaSecurity, kittui.TabID(secFirewall))
	m.setZone(kittui.ZoneRows)
	return cmd
}
