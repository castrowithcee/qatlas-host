package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// newLists builds the lists of the areas that show one, in the text of the model.
func (m *Model) newLists(text kittui.Translator) (err error) {
	if m.list, err = m.newStackList(text); err != nil {
		return err
	}
	if m.runsList, err = m.newRunsList(text); err != nil {
		return err
	}
	if m.ctList, err = m.newContainerList(text); err != nil {
		return err
	}
	if m.propList, err = m.newProposalList(text); err != nil {
		return err
	}
	if m.inbox.list, err = m.newInboxList(text); err != nil {
		return err
	}
	return m.buildControl(text)
}

// refillLists sets the rows of the lists again from what was read, after the lists were built anew.
func (m *Model) refillLists() {
	if m.loaded {
		m.fillStacks()
	}
	if m.ct.loaded {
		m.fillContainers()
	}
	if m.prop.loaded {
		m.fillProposals()
	}
	if m.chg.read.loaded {
		m.fillChangesPage()
	}
	m.fillInbox()
	if err := m.buildControl(m.text); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// reloadPlain asks the coupled hosts now when Control is shown, and the changes when their page is.
func (m *Model) reloadPlain() tea.Cmd {
	if m.area == areaChanges {
		return m.readChangesPage()
	}
	if m.area == areaControl {
		return m.ctl.Reload()
	}
	return nil
}

// listTyped gives a key to the list of the area that has the text focus, which opens its row on enter.
func (m *Model) listTyped(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case m.area == areaChanges:
		return m.changesPageTyped(msg)
	case m.area == areaContainers && !m.ctv.open:
		return m.ctKey(msg)
	case m.area == areaRuns:
		open, handled := m.runsList.Update(msg)
		return m.openLog(open), handled
	case m.area == areaProposals && !m.pv.open:
		open, handled := m.propList.Update(msg)
		return m.openProposal(open), handled
	case m.area == areaInbox && !m.pv.open:
		open, handled := m.inbox.list.Update(msg)
		return m.openInboxRow(open), handled
	case m.area == areaControl && !m.ctl.Open():
		return m.ctl.Update(msg)
	}
	return nil, false
}

// scrolls reports whether the screen shows a text that scrolls, which gets a position counter.
func (m *Model) scrolls() bool {
	return m.area == areaDetail || m.area == areaContainers && m.ctv.open || (m.area == areaProposals || m.area == areaInbox) && m.pv.open ||
		m.area == areaControl && m.ctl.Open() || m.area == areaSoftware && m.sw.page != swRoutes && m.sw.open != "" && !m.formShown() || m.modal != nil && m.modal.sheet()
}
