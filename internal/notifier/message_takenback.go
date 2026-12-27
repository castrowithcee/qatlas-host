package notifier

// takenBackMessage writes the notification of a change-taken-back event: the deadline of a change of the host that
// was not confirmed or did not succeed passed, so the root helper took it back, or tried to and failed.
func takenBackMessage(ev Event) (string, []string) {
	what := "Change " + ev.JournalID + " (" + ev.Action + "): " + ev.Sentence
	if ev.Cause == CauseRevertFailed {
		return "Host: change could not be taken back", []string{
			"This change was not confirmed from a new login or did not succeed, and at its deadline taking it back failed. The change may still stand. Check the host and undo it by hand.",
			what, "Time: " + utc(ev.Time)}
	}
	return "Host: change taken back", []string{
		"This change was not confirmed from a new login or did not succeed, so it was taken back at its deadline.",
		what, "Time: " + utc(ev.Time)}
}
