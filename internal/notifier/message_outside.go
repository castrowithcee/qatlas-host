package notifier

import "strings"

// noticeMessage writes the notification of a stopped-outside or stacks-held event and, for any other event, the one
// of readinessMessage.
func noticeMessage(ev Event) (string, []string) {
	switch ev.Type {
	case EventStoppedOutside:
		return stoppedOutsideMessage(ev)
	case EventStacksHeld:
		return stacksHeldMessage(ev)
	}
	return readinessMessage(ev)
}

// stoppedOutsideBody sets the fields of a stopped-outside event in b and leaves any other event alone.
func stoppedOutsideBody(b *body, ev Event) {
	if ev.Type == EventStoppedOutside {
		b.Stopped, b.WholeStack, b.Container, b.Since, b.At = ev.Stopped, ev.WholeStack, ev.Container, utc(ev.Since), utc(ev.Time)
	}
}

// stoppedOutsideMessage writes the notice of a stack with containers stopped or removed outside qhost. It is no
// failure, and nothing tells when they run again.
func stoppedOutsideMessage(ev Event) (string, []string) {
	subject := "Stack " + ev.Stack + ": containers stopped outside qhost"
	text := []string{"Containers of stack " + ev.Stack + " were stopped or removed outside qhost. The rest of the stack is monitored as before."}
	if ev.WholeStack {
		subject = "Stack " + ev.Stack + " stopped outside qhost"
		text = []string{"Stack " + ev.Stack + " was stopped or removed outside qhost. It stays off: no commit, update or maintenance window starts it."}
	}
	if len(ev.Stopped) > 0 {
		text = append(text, "Stopped: "+strings.Join(ev.Stopped, ", "))
	}
	return subject, append(text, "Since: "+utc(ev.Since), "To run it again, start the stack in qhost.")
}
