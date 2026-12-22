package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// ownAreaFooter is the key line of an area that is a screen of its own with keys: Security, Backups and Control.
func (m *Model) ownAreaFooter(common, nav []kittui.Hint) []kittui.Hint {
	switch m.area {
	case areaBackups:
		return m.backupsFooter(common, nav)
	case areaControl:
		return m.controlFooter(common, nav)
	case areaNetwork:
		return m.networkFooter(common, nav)
	}
	return m.securityFooter(common, nav)
}

// listAreaFooter is the key line of the Containers, Proposals, Changes and Software areas, each a list that opens a detail.
func (m *Model) listAreaFooter(common, nav []kittui.Hint) []kittui.Hint {
	back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
	switch {
	case m.area == areaSoftware:
		return m.softwareFooter(common, nav)
	case m.area == areaChanges:
		return m.changesPageFooter(common, nav)
	case m.admShown():
		return m.listFooter(m.adm.list, len(m.adm.rows), textKeyMultiPreview, append([]kittui.Hint{back}, append(m.multiHints(), common...)...), nav)
	case m.area == areaContainers && m.ctv.open:
		return append(append(append([]kittui.Hint{back, containerLogsHint()},
			append(append(append(containerActionHints(), m.adoptHints()...), m.stackDetailHints()...), m.statsHints()...)...), common...), scrollHints()...)
	case m.area == areaContainers:
		if len(m.ctRows) > 0 {
			common = append(append([]kittui.Hint{containerLogsHint()}, append(append(containerActionHints(), m.adoptHints()...), m.stackDetailHints()...)...), append(m.multiOpenHints(), common...)...)
		}
		return m.listFooter(m.ctList, len(m.ctRows), textKeyDetails, common, nav)
	case m.area == areaInbox && !m.pv.open:
		return m.inboxFooter(common, nav)
	case m.pv.open:
		return append(append(append([]kittui.Hint{back}, m.proposalHints()...), common...), scrollHints()...)
	}
	if len(m.propByID) > 0 {
		common = append(append([]kittui.Hint{m.tickHint()}, m.batchHints()...), common...)
	}
	return m.listFooter(m.propList, len(m.propByID)+len(m.prop.hov), textKeyDetails, common, nav)
}
