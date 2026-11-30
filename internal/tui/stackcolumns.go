package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// stackColumns are the columns of the Stacks area; tones colours a cell by its text.
func stackColumns(t kittui.Translator, tones map[string]kittui.TextStyle) []kittui.Column {
	short := func(pairs ...kittui.TextID) map[string]string {
		m := map[string]string{}
		for i := 0; i+1 < len(pairs); i += 2 {
			if long, s := t.Lookup(pairs[i]), t.Lookup(pairs[i+1]); long != s {
				m[long] = s
			}
		}
		return m
	}
	tone := func(cell string) kittui.TextStyle {
		if t, ok := tones[cell]; ok {
			return t
		}
		return kittui.StyleText
	}
	return []kittui.Column{
		{Title: textColStack},
		{Title: textColCurrent},
		{Title: textColAvailable, Short: short(textAvailError, textAvailErrorS, textAvailNotComparable, textAvailNotComparableS)},
		{Title: textColMode, Optional: true},
		{Title: textColState, Tone: tone, Short: short(textStateRollbackPause, textStateRollbackPauseS,
			textStateCtrFailed, textStateCtrFailedS, textStateRepairHalted, textStateRepairHaltedS, textStatePending, textStatePendingS, textStateNotDeployed, textStateNotDeployedS,
			textStateUnreadable, textStateUnreadableS, textStateNeedsDirs, textStateNeedsDirsS, textStateFailed, textStateFailedS)},
		{Title: textColLastRun, Optional: true, Tone: tone},
		{Title: textColFindings, Flex: true, Tone: tone},
	}
}

var stateTexts = map[stackState]kittui.TextID{
	stateRunning: textStateRunning, stateRollbackPause: textStateRollbackPause, stateUnreadable: textStateUnreadable,
	stateRemoved: textStateRemoved, stateStopped: textStateStopped, statePaused: textStatePaused, statePinned: textStatePinned,
	stateContainerFailed: textStateCtrFailed, stateRepairHalted: textStateRepairHalted,
	stateFailed: textStateFailed, statePending: textStatePending, stateDeployed: textStateDeployed, stateObserving: textStateObserving,
	stateNotDeployed: textStateNotDeployed, stateNeedsDirs: textStateNeedsDirs,
}

var stateTones = map[stackState]kittui.TextStyle{
	stateRunning: kittui.StyleActive, stateRollbackPause: kittui.StyleFail, stateUnreadable: kittui.StyleFail,
	stateRemoved: kittui.StyleHint, stateStopped: kittui.StyleWarn, statePaused: kittui.StyleWarn, statePinned: kittui.StyleWarn,
	stateContainerFailed: kittui.StyleFail, stateRepairHalted: kittui.StyleFail,
	stateFailed: kittui.StyleFail, statePending: kittui.StyleWarn, stateDeployed: kittui.StyleOK, stateObserving: kittui.StyleWarn,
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
	"rollback-failed": textResultRollbackFailed,
}

var modeTexts = map[string]kittui.TextID{
	"automatic": textModeAutomatic, "manual": textModeManual, "none": textModeNone,
}
