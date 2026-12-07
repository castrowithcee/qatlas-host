package notifier

import "time"

// SetIdle sets the hook the digest goroutine calls each time it starts to wait.
func SetIdle(c *DispatchConfig, f func(collected int)) { c.idle = f }

// DigestText is the text of the digest of events, all reported at at.
func DigestText(evs []Event, at time.Time) string {
	var ps []pending
	for _, ev := range evs {
		ps = append(ps, pending{ev: ev, at: at})
	}
	return digestMessage(ps, 0).Text
}

// Settled marks the events that settle each other.
func Settled(evs []Event) []bool { return settled(evs) }
