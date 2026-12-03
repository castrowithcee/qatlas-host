package notifier

// laterMessage writes the notification of a check-failed event and, for any other event, the one of
// readinessMessage. The reason of a check-failed event is its Error.
func laterMessage(ev Event) (string, []string) {
	if ev.Type != EventCheckFailed {
		return readinessMessage(ev)
	}
	return "Stack " + ev.Stack + ": registry check failed", []string{
		"The registry check of stack " + ev.Stack + " failed in the maintenance window, also after the repeats within it, so its versions were not checked and it was not updated in this window."}
}
