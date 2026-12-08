package notifier

// takenBackMessage writes the notification of a change-taken-back event: nobody confirmed a change of the host
// before its deadline, so the root helper took it back, or tried to and failed.
func takenBackMessage(ev Event) (string, []string) {
	what := "Change " + ev.JournalID + " (" + ev.Action + "): " + ev.Sentence
	if ev.Cause == CauseRevertFailed {
		return "Host: change could not be taken back", []string{
			"Nobody confirmed this change from a new login before its deadline, and taking it back failed. The change may still stand. Check the host and undo it by hand.",
			what, "Time: " + utc(ev.Time)}
	}
	return "Host: change taken back", []string{
		"Nobody confirmed this change from a new login before its deadline, so it was taken back.",
		what, "Time: " + utc(ev.Time)}
}
