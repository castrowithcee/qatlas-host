package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// settingsFormFor opens the form the stack settings were read for, a form page only while it is shown.
func (m *Model) settingsFormFor(op settingOp, res control.StackSettingsResult) tea.Cmd {
	if !m.detailTabTakes(op) {
		return nil
	}
	switch op {
	case opStackSettingsBackup:
		return m.backupFormFor(res)
	case opStackSettingsCompose:
		return m.composeFormFor(res)
	case opStackSettingsCheck:
		return m.checkFormFor(res)
	case opStackSettingsGrant:
		return m.grantFormFor(res)
	}
	return m.updateFormFor(res)
}
