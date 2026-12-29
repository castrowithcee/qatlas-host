package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// backupPage is a page of the Backups area: its tab ID. The targets are the first page, the regular backup of the
// host the second, the restore of a whole host the third.
type backupPage string

const (
	bkTargets backupPage = "targets"
	bkRegular backupPage = "regular"
)

// backupTabs are the pages of the area.
func backupTabs() []kittui.Tab {
	return []kittui.Tab{{ID: kittui.TabID(bkTargets), Title: textPageBkTargets}, {ID: kittui.TabID(bkRegular), Title: textPageBkRegular},
		{ID: kittui.TabID(bkWhole), Title: textPageGuide}}
}

// backupTab is the page of an entry of the sidebar; an unknown tab leaves the page shown.
func (m *Model) backupTab(tab kittui.TabID) backupPage {
	if p := backupPage(tab); p == bkTargets || p == bkRegular || p == bkWhole {
		return p
	}
	return m.bk.page
}

// selectBackupTab shows the page of an entry of the sidebar and reads what it shows.
func (m *Model) selectBackupTab(tab kittui.TabID) tea.Cmd {
	m.bk.page = m.backupTab(tab)
	m.setZone(kittui.ZoneSidebar)
	return m.readBackupsPage()
}

// readBackupsPage reads what the page shown needs; the targets are read on either page, since the regular backup chooses
// one of them. Snapshots read from a target give way to those of the regular backup.
func (m *Model) readBackupsPage() tea.Cmd {
	m.bk.reg.shown = nil
	if m.bk.page == bkRegular {
		return tea.Batch(m.readBackupTargets(), m.readBackupRegular())
	}
	if m.bk.page == bkWhole {
		return tea.Batch(m.readBackupTargets(), m.readBackupRegular(), m.enterGuide())
	}
	return m.readBackupTargets()
}

// backupsView draws the page shown.
func (m *Model) backupsView(width, height int) string {
	if m.bk.page == bkWhole {
		return m.guideView(width, height)
	}
	if m.bk.page == bkRegular {
		return m.backupRegularView(width, height)
	}
	return m.backupTargetsView(width, height)
}

func (m *Model) backupsKey(id kittui.ActionID) (tea.Cmd, bool) {
	if m.doctorShown() {
		return m.tabKey(id) // the findings cover the page, so its keys do nothing
	}
	if m.bk.page == bkWhole {
		return m.guideKey(id)
	}
	if m.bk.page == bkRegular {
		return m.backupRegularKey(id)
	}
	return m.backupTargetsKey(id)
}

func (m *Model) backupsFooter(common []kittui.Hint) []kittui.Hint {
	if m.bk.page == bkWhole {
		return m.guideFooter(common)
	}
	if m.bk.page == bkRegular {
		return m.backupRegularFooter(common)
	}
	return m.backupTargetsFooter(common)
}

func (m *Model) backupsButtons() []kittui.Hint {
	if m.bk.page == bkWhole {
		return m.guideButtons()
	}
	if m.bk.page == bkRegular {
		return m.backupRegularButtons()
	}
	return m.backupTargetsButtons()
}

// backupsAction runs a key of the page shown; handled is false for a key it has no action for.
func (m *Model) backupsAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if m.bk.page == bkWhole {
		return m.guideAction(id)
	}
	if m.bk.page == bkRegular {
		return m.backupRegularAction(id)
	}
	return m.backupTargetsAction(id)
}
