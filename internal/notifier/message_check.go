package notifier

import "strconv"

// laterMessage writes the notification of a patch-available or check-failed event and, for any other event, the
// one of readinessMessage. The reason of a check-failed event is its Error.
func laterMessage(ev Event) (string, []string) {
	switch ev.Type {
	case EventPatchAvailable:
		return patchMessage(ev)
	case EventRebootRequired:
		return rebootMessage(ev)
	case EventChangeTakenBack:
		return takenBackMessage(ev)
	case EventStationAction:
		return stationActionMessage(ev)
	case EventOOMKilled, EventServiceFailed, EventServiceRecovered:
		return hostAlertMessage(ev)
	case EventResourceWarning, EventResourceCritical, EventResourceResolved:
		return resourceMessage(ev)
	case EventLoginNewOrigin, EventLoginRoot, EventLoginFailures, EventAdminAdded, EventSSHKeyAdded, EventPortOpened, EventBreakInSuspicion, EventAutostartAdded, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction:
		return securityMessage(ev)
	case EventSecurityAlert, EventSecurityFinding:
		return securityFindingMessage(ev)
	case EventSecurityReport:
		return securityReportMessage(ev)
	case EventResourceLimitNear:
		return limitMessage(ev)
	case EventRecurringFailure:
		return recurringMessage(ev)
	case EventProposalSubmitted:
		return proposalMessage(ev)
	case EventBackupFailed, EventBackupDone, EventBackupCheckFailed:
		return backupMessage(ev)
	case EventCheckFailed:
		return checkFailedMessage(ev)
	}
	return noticeMessage(ev)
}

func checkFailedMessage(ev Event) (string, []string) {
	text := "The registry check of stack " + ev.Stack + " failed in the maintenance window, also after the repeats within it, so its versions were not checked and it was not updated in this window."
	if ev.SkippedInRow >= 2 {
		text += " It is the " + strconv.Itoa(ev.SkippedInRow) + ". window in a row that skipped the stack."
	}
	return "Stack " + ev.Stack + ": registry check failed", []string{text}
}
