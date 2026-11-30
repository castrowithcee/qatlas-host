package notifier

// readinessMessage writes the notification of the readiness events and the generic one of any other event.
func readinessMessage(ev Event) (string, []string) {
	switch ev.Type {
	case EventNotReady:
		return "Stack " + ev.Stack + " started, not ready",
			[]string{"Run " + ev.Run + " started commit " + short(ev.Commit) + ", but the HTTP check did not pass in time. The stack was not rolled back."}
	case EventReady:
		return "Stack " + ev.Stack + " is ready", []string{"Stack " + ev.Stack + " answers the HTTP check at commit " + short(ev.Commit) + "."}
	}
	return "Event " + ev.Type + " for stack " + ev.Stack, nil
}
