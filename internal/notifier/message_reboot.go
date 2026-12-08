package notifier

import "strings"

// rebootMessage writes the notification of a reboot-required event: the host needs a restart to finish its
// updates, and it is not restarted by itself.
func rebootMessage(ev Event) (string, []string) {
	text := []string{"The host needs a restart to finish its updates. Until then it keeps running with the old versions. " +
		"A restart stops all services and stacks for a short time, and qhost does not restart the host by itself."}
	switch {
	case len(ev.Packages) > 0:
		text = append(text, "Asked for by: "+strings.Join(ev.Packages, ", "))
	case ev.Cause == CauseKernel:
		text = append(text, "A newer kernel is installed than the one running.")
	}
	return "Host: restart needed", text
}
