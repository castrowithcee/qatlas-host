package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// A guided restore that is not finished is offered on the overview, where the interface starts then with the line
// selected. The progress is for root only, so the line knows no more than that there is one; it leads to the step of the
// restore on the page Backups > Restore a host, which reads the rest as root.

const restoreKey = "host:restore"

const (
	textOvRestore   kittui.TextID = "overview.restore"
	textOvRestoreGo kittui.TextID = "overview.restore.go"
)

// restoreOffer is what the overview knows about a guided restore.
type restoreOffer struct {
	// src says that one is not finished; nil never offers it.
	src     func() bool
	pending bool
	// resume says that the step to go on with opens once the progress is read.
	resume bool
}

func (m *Model) readRestorePending() {
	if m.restore.src != nil {
		m.restore.pending = m.restore.src()
	}
}

// offerRestore starts the interface on the line of a restore that is not finished.
func (m *Model) offerRestore(src func() bool) {
	m.restore.src = src
	m.readRestorePending()
	if m.restore.pending {
		m.area, m.ov.key = areaOverview, restoreKey
		m.setZone(kittui.ZoneRows)
	}
}

func (m *Model) restoreLines() []ovLine {
	if !m.restore.pending {
		return nil
	}
	return []ovLine{{key: restoreKey, label: m.text.Lookup(textOvRestore), word: m.text.Lookup(textOvRestoreGo), tone: kittui.StyleWarn, area: areaBackups}}
}

// resumeRestore opens the page of the restore on the step to go on with.
func (m *Model) resumeRestore() tea.Cmd {
	m.restore.resume = true
	m.bk.page = bkWhole
	cmd := m.enter(areaBackups)
	m.ov.from = areaBackups
	return tea.Batch(cmd, m.readGuide())
}
