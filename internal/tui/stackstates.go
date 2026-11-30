package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

var stateTexts = map[stackState]kittui.TextID{
	stateRunning: textStateRunning, stateRollbackPause: textStateRollbackPause, stateUnreadable: textStateUnreadable,
	stateRemoved: textStateRemoved, stateStopped: textStateStopped, statePaused: textStatePaused, statePinned: textStatePinned,
	stateContainerFailed: textStateCtrFailed, stateRepairHalted: textStateRepairHalted,
	stateFailed: textStateFailed, stateNotReady: textStateNotReady, statePending: textStatePending, stateDeployed: textStateDeployed, stateObserving: textStateObserving,
	stateNotDeployed: textStateNotDeployed, stateNeedsDirs: textStateNeedsDirs,
}

var stateTones = map[stackState]kittui.TextStyle{
	stateRunning: kittui.StyleActive, stateRollbackPause: kittui.StyleFail, stateUnreadable: kittui.StyleFail,
	stateRemoved: kittui.StyleHint, stateStopped: kittui.StyleWarn, statePaused: kittui.StyleWarn, statePinned: kittui.StyleWarn,
	stateContainerFailed: kittui.StyleFail, stateRepairHalted: kittui.StyleFail,
	stateFailed: kittui.StyleFail, stateNotReady: kittui.StyleWarn, statePending: kittui.StyleWarn, stateDeployed: kittui.StyleOK, stateObserving: kittui.StyleWarn,
	stateNotDeployed: kittui.StyleHint, stateNeedsDirs: kittui.StyleWarn,
}

var failureKinds = map[string]kittui.TextID{
	"exited": textFailureExited, "unhealthy": textFailureUnhealthy, "restart-loop": textFailureRestartLoop,
	"missing": textFailureMissing,
}

// lastRunLayout is the time of the last run; the year is left out to keep the column narrow.
const lastRunLayout = "01-02 15:04"

var resultTexts = map[string]kittui.TextID{
	"succeeded": textResultSucceeded, "failed": textResultFailed, "rolled-back": textResultRolledBack,
	"rollback-failed": textResultRollbackFailed, "not-ready": textResultNotReady,
}

var modeTexts = map[string]kittui.TextID{
	"automatic": textModeAutomatic, "manual": textModeManual, "none": textModeNone,
}
