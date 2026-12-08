package notifier

import "time"

// hostAlertMessage writes the notification of an oom-killed, service-failed or service-recovered event. Each says
// what happened, to which program or service and when, so an admin can look it up.
func hostAlertMessage(ev Event) (string, []string) {
	switch ev.Type {
	case EventOOMKilled:
		what := "The program " + ev.Program
		if ev.Unit != "" {
			what += " of the service " + ev.Unit
		}
		return "Host: out of memory, " + ev.Program + " ended", []string{
			what + " was ended by the kernel because the memory of the host was full.",
			"Time: " + utc(ev.Since)}
	case EventServiceFailed:
		text := []string{"The service " + ev.Unit + " is in the failed state: it ended with an error or was ended by a signal, and systemd does not start it again."}
		if !ev.Since.IsZero() {
			text = append(text, "Failed since: "+utc(ev.Since))
		}
		return "Host: service " + ev.Unit + " failed", text
	}
	text := []string{"The service " + ev.Unit + " is not in the failed state any more."}
	if !ev.Since.IsZero() && !ev.Time.IsZero() {
		text = append(text, "Failed since: "+utc(ev.Since)+" (down for "+ev.Time.Sub(ev.Since).Round(time.Second).String()+")")
	}
	return "Host: service " + ev.Unit + " is fine again", text
}
