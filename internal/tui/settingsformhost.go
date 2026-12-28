package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// submitHostForm submits the forms of System: users, groups, folders and the password of a proposal.
func (m *Model) submitHostForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formUserKeyAdd, formUserKeyRemove, formUserDelete, formUserLock, formGroupCreate, formGroupMembers, formGroupRename:
		return m.submitAccountForm(f, v)
	case formFwOpen, formFwClose, formFwReason, formStackPort, formStackExport, formStackExportKey, formStackImport:
		return m.submitFirewall(f, v)
	case formAssessReason, formSSHPort, formFsAdmin, formFsPort, formFsAreas, formFsFile, formFsFilePassword, formFsProfile, formSecurityClear, formReaction:
		return m.submitSecurityForm(f, v)
	case formHostFolder:
		return m.submitFolderChange(f, v)
	case formHostACL:
		return m.submitACLChange(f, v)
	case formFileNew, formFileRename, formFileCopy:
		return m.submitFileForm(f, v)
	case formAutoUpdates:
		return m.submitAutoUpdates(f, v)
	case formProposalPassword, formOfferPassword:
		return m.submitProposalPassword(f, v)
	case formStationInvite, formControl, formStationAccess, formStationPerm:
		return m.submitStationForm(f, v)
	case formProfileAssign, formProfileRemove, formProfileSource, formProfileHostKey, formProfileTake, formProfilePassword, formProfileExportAdmin, formProfileExportSave:
		return m.submitProfileForm(f, v)
	case formRecipe, formRoute, formVPNSetup, formNSDomain, formVPNInvite, formVPNAccept, formVPNRemove, formVPNJoin, formVPNCopy, formVPNDevice, formVPNTakeOver, formVPNMoveExport, formVPNMoveImport:
		return m.submitSoftwareForm(f, v)
	case formLogsFilter, formResources:
		return m.submitMonitoringForm(f, v)
	case formBackupTarget, formBackupAccess, formBackupKey, formBackupEnable, formBackupAdopt, formBackupAdoptKey, formBackupAttachKey, formBackupRestore, formBackupCompare, formBackupRestoreStack, formBackupExport, formBackupImport, formBackupImportPick, formGuideVault:
		return m.submitBackupForm(f, v)
	case formRekey, formStackLimits, formStackRemove, formHandoverImport, formHandoverRemove, formHandoverResolve:
		return m.submitStackForm(f, v)
	}
	return m.submitVault(f, v)
}

// submitMonitoringForm submits the forms of the pages of Monitoring.
func (m *Model) submitMonitoringForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.kind == formResources {
		return m.submitResources(f, v)
	}
	return m.submitLogsFilter(f, v)
}

// submitAccountForm submits the forms of the users and groups of System.
func (m *Model) submitAccountForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formUserKeyAdd:
		return m.submitUserKeyAdd(f, v)
	case formUserKeyRemove:
		return m.submitUserKeyRemove(f, v)
	case formUserDelete:
		return m.submitUserDelete(f, v)
	case formUserLock:
		return m.submitUserLock(f, v)
	case formGroupCreate:
		return m.submitGroupCreate(f, v)
	case formGroupMembers:
		return m.submitGroupMembers(f, v)
	case formGroupRename:
		return m.submitGroupRename(f, v)
	}
	return nil
}
