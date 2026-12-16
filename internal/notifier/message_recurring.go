package notifier

import "strconv"

// EventRecurringFailure is a container that failed on at least three days of a week at the same time of day. It
// comes from the deploy service: once when the pattern is found, and then as a summary of the single failures,
// which are not sent any more, every seven days while it lasts.
const EventRecurringFailure = "recurring-failure"

// MaxRecurring is how many failures a recurring-failure event lists, the latest ones.
const MaxRecurring = 20

// RecurringInfo describes the failures of a container. Usual is their usual time of day, Failures those since the
// last message, More the older ones left out. Summary is set on a message after the first one. Times are in UTC.
type RecurringInfo struct {
	Usual    string          `json:"usual"`
	Summary  bool            `json:"summary,omitempty"`
	Failures []RecurringTime `json:"failures"`
	More     int             `json:"more,omitempty"`
}

// RecurringTime is one failure; Other is set when it is not at the usual time of day.
type RecurringTime struct {
	At    string `json:"at"`
	Other bool   `json:"other_time,omitempty"`
}

// recurringMessage writes the notification of a recurring-failure event in plain words.
func recurringMessage(ev Event) (string, []string) {
	what := "container " + ev.Container + " of stack " + ev.Stack
	subject := "Stack " + ev.Stack + ": container " + ev.Container + " fails again and again"
	r := ev.Recurring
	if r == nil {
		return subject, nil
	}
	subject += " around " + r.Usual + " UTC"
	text := []string{"The " + what + " fails again and again at about the same time of day, around " + r.Usual + " UTC. Its failures:"}
	if r.Summary {
		text = []string{"The " + what + " failed " + times(len(r.Failures)+r.More) + " since the last message. It usually fails around " + r.Usual + " UTC."}
	}
	other := false
	for _, f := range r.Failures {
		line := "- " + f.At + " UTC"
		if f.Other {
			line += " (another time than usual)"
			other = true
		}
		text = append(text, line)
	}
	if r.More > 0 {
		text = append(text, "and "+strconv.Itoa(r.More)+" earlier ones")
	}
	text = append(text, "A common cause is a scheduled job inside the container, such as a nightly cleanup or backup. Look at what runs in it at that time.")
	if other {
		text = append(text, "The failures at another time may have another cause.")
	}
	return subject, append(text, "qhost does not report every single failure of this container now but sends a summary every 7 days, until it has not failed for 7 days. "+
		"If restarts do not get it running again, or the stack stays not ready for 15 minutes, qhost still reports that. The service log has every failure, the stack page the latest ones.")
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return strconv.Itoa(n) + " times"
}
