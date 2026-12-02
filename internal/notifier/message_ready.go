package notifier

import "time"

// readinessMessage writes the notification of the readiness events and the generic one of any other event. A
// not-ready with a run comes from the run; without one, and every ready, from the monitor, with Since when
// the stack stopped being ready.
func readinessMessage(ev Event) (string, []string) {
	switch {
	case ev.Type == EventNotReady && ev.Cause == CauseBackupMissing:
		return "Stack " + ev.Stack + " not ready, update not rolled back", []string{
			"Stack " + ev.Stack + " was not ready at the end of the observation time after its update, but the update was " +
				"not rolled back: the backup of the update is missing. Nothing was changed.",
			"No further rollback or restart is tried until an operator resumes the stack.", "Not ready since: " + utc(ev.Since)}
	case ev.Type == EventNotReady && ev.Run == "":
		return "Stack " + ev.Stack + " not ready", []string{
			"Stack " + ev.Stack + " no longer passes its HTTP check. It is not restarted.", "Since: " + utc(ev.Since)}
	case ev.Type == EventNotReady:
		return "Stack " + ev.Stack + " started, not ready",
			[]string{"Run " + ev.Run + " started commit " + short(ev.Commit) + ", but the HTTP check did not pass in time. The stack was not rolled back."}
	case ev.Type == EventReady:
		return "Stack " + ev.Stack + " is ready", []string{"Stack " + ev.Stack + " passes its HTTP check again.",
			"Not ready since: " + utc(ev.Since) + " (for " + ev.Time.Sub(ev.Since).Round(time.Second).String() + ")"}
	}
	return "Event " + ev.Type + " for stack " + ev.Stack, nil
}

// observedText is the text of a run that did what did to an update under observation, by its cause; ok is false
// for a run of any other cause.
func observedText(ev Event, did string) (string, bool) {
	what := "failed in the observation time"
	switch ev.Cause {
	case CauseObservation:
	case CauseNotReady:
		what = "was not ready at the end of the observation time"
	default:
		return "", false
	}
	return "Stack " + ev.Stack + " " + what + " after its update to commit " + short(ev.Commit) + "; run " + ev.Run + " " + did + ".", true
}
