package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// notifyEvents are the events a channel can choose, in the order the form shows them.
var notifyEvents = []struct {
	id   string
	text kittui.TextID
}{
	{control.NotifyEventSucceeded, textEventSucceeded}, {control.NotifyEventFailed, textEventFailed},
	{control.NotifyEventRolledBack, textEventRolledBack}, {control.NotifyEventRollbackFailed, textEventRollbackFailed},
	{control.NotifyEventContainerFailed, textEventContainerFailed}, {control.NotifyEventRecovered, textEventRecovered},
	{control.NotifyEventRecoveryFailed, textEventRecoveryFailed}, {control.NotifyEventStoppedOutside, textEventStoppedOutside},
	{control.NotifyEventStacksHeld, textEventStacksHeld},
	{control.NotifyEventUpdateAvailable, textEventUpdateAvailable},
	{control.NotifyEventPatchAvailable, textEventPatchAvailable},
	{control.NotifyEventNotReady, textEventNotReady}, {control.NotifyEventReady, textEventReady},
	{control.NotifyEventCheckFailed, textEventCheckFailed}, {control.NotifyEventResourceLimitNear, textEventLimitNear},
	{control.NotifyEventRecurringFailure, textEventRecurring}, {control.NotifyEventProposalSubmitted, textEventProposal},
	{control.NotifyEventRebootRequired, textEventRebootRequired},
	{control.NotifyEventChangeTakenBack, textEventChangeTakenBack},
	{control.NotifyEventOOMKilled, textEventOOMKilled}, {control.NotifyEventServiceFailed, textEventServiceFailed},
	{control.NotifyEventServiceRecovered, textEventServiceRecovered},
	{control.NotifyEventLoginNewOrigin, textEventLoginNewOrigin}, {control.NotifyEventLoginRoot, textEventLoginRoot},
	{control.NotifyEventLoginFailures, textEventLoginFailures}, {control.NotifyEventAdminAdded, textEventAdminAdded},
	{control.NotifyEventSSHKeyAdded, textEventSSHKeyAdded}, {control.NotifyEventPortOpened, textEventPortOpened},
	{control.NotifyEventBackupFailed, textEventBackupFailed}, {control.NotifyEventBackupDone, textEventBackupDone},
	{control.NotifyEventBackupCheckFailed, textEventBackupCheckFailed},
	{control.NotifyEventResourceWarning, textEventResourceWarning}, {control.NotifyEventResourceCritical, textEventResourceCritical},
	{control.NotifyEventResourceResolved, textEventResourceResolved},
	{control.NotifyEventSecurityAlert, textEventSecurityAlert}, {control.NotifyEventSecurityFinding, textEventSecurityFinding},
	{control.NotifyEventStationAction, textEventStationAction},
	{control.NotifyEventBreakInSuspicion, textEventBreakInSuspicion},
	{control.NotifyEventAutostartAdded, textEventAutostartAdded}, {control.NotifyEventRootAccessAdded, textEventRootAccessAdded},
	{control.NotifyEventProgramChanged, textEventProgramChanged},
	{control.NotifyEventSystemFilesChanged, textEventSystemFiles},
	{control.NotifyEventBreakInReaction, textEventBreakInReaction},
}
