package tui

import (
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var stateTexts = map[stackState]kittui.TextID{
	stateRunning: textStateRunning, stateRollbackPause: textStateRollbackPause, stateUnreadable: textStateUnreadable,
	stateRemoved: textStateRemoved, stateStopped: textStateStopped, stateStoppedOutside: textStateStoppedOutside, statePaused: textStatePaused, statePinned: textStatePinned,
	stateContainerFailed: textStateCtrFailed, stateRepairHalted: textStateRepairHalted,
	stateFailed: textStateFailed, stateNotReady: textStateNotReady, statePending: textStatePending, stateDeployed: textStateDeployed, stateObserving: textStateObserving,
	stateNotDeployed: textStateNotDeployed, stateNeedsDirs: textStateNeedsDirs,
}

var stateTones = map[stackState]kittui.TextStyle{
	stateRunning: kittui.StyleActive, stateRollbackPause: kittui.StyleFail, stateUnreadable: kittui.StyleFail,
	stateRemoved: kittui.StyleHint, stateStopped: kittui.StyleWarn, stateStoppedOutside: kittui.StyleWarn, statePaused: kittui.StyleWarn, statePinned: kittui.StyleWarn,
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

var ceilingTexts = map[string]kittui.TextID{
	"patch": textCeilingPatch, "minor": textCeilingMinor, "major": textCeilingMajor,
}

// modeShortTexts are the modes in the short form the table cell uses beside a ceiling.
var modeShortTexts = map[string]kittui.TextID{"automatic": textModeAutomaticShort, "manual": textModeManualShort}

var modeTexts = map[string]kittui.TextID{
	"automatic": textModeAutomatic, "manual": textModeManual, "none": textModeNone,
}

// runState is the state of a stack that nothing holds or blocks, from its last run, its readiness and its
// deployment. Not being ready ranks above a running observation, which a not-ready run starts as well.
func runState(st control.StackStatus) stackState {
	switch {
	case slices.Contains(failedResults, st.LastRun):
		return stateFailed
	case st.NotReady != nil:
		return stateNotReady
	case st.Observe != nil:
		return stateObserving
	case st.Pending != "":
		return statePending
	case st.Deployed != "":
		return stateDeployed
	}
	return stateNotDeployed
}
