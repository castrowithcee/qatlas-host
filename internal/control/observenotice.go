package control

import "time"

// The actions an observation notice names. Clients use these keys for their own wording, such as a translation.
const (
	ObserveActionStop          = "stop"
	ObserveActionStart         = "start"
	ObserveActionRestart       = "restart"
	ObserveActionDeploy        = "deploy"
	ObserveActionRollback      = "rollback"
	ObserveActionBackupRestore = "backup-restore"
	ObserveActionSettingsSet   = "settings-set"
	observeNothingReturnsAfter = "Nothing returns the update automatically afterwards."
)

var observeConsequences = map[string]string{
	ObserveActionStop:          "Stopping turns off the monitoring, so the automatic return to the old version no longer happens.",
	ObserveActionStart:         "Starting does not end the observation; the stack's check runs right after.",
	ObserveActionRestart:       "Restarting interrupts a data migration that is still running.",
	ObserveActionDeploy:        "A run ends the observation. " + observeNothingReturnsAfter,
	ObserveActionRollback:      "The return is a run and ends the observation. " + observeNothingReturnsAfter,
	ObserveActionBackupRestore: "Restoring replaces the current data, and a later automatic return restores the backup of the update over it again.",
	ObserveActionSettingsSet: "The settings are committed to the stack's repository, and the run that deploys them ends the observation. " +
		observeNothingReturnsAfter,
}

// ObserveConsequence is what the action does to a running observation, in English; empty for an unknown action.
func ObserveConsequence(action string) string { return observeConsequences[action] }

// ObserveNotice is the warning (the Notice of the results of these actions) for an action while the observation o runs: when it ends and what the action
// does to it. It is empty when no observation runs or the action is unknown. It holds no data of the stack.
func ObserveNotice(action string, o *ObserveInfo) string {
	c := observeConsequences[action]
	if o == nil || c == "" {
		return ""
	}
	return "An observation after an update is running until " + o.Until.UTC().Format(time.RFC3339) + ". " + c
}
