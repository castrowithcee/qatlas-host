package notifier

import "slices"

// MaxDigestWait is the longest quiet time, in seconds, a channel may wait for another event.
const MaxDigestWait = 600

// DefaultDigestWait is the quiet time, in seconds, of a new channel of a type that collects events. A webhook
// never waits.
const DefaultDigestWait = 60

// DefaultImmediateEvents are the events that never wait unless the channel selected neither.
var DefaultImmediateEvents = []string{EventRollbackFailed, EventRecoveryFailed}

// digestType tells whether channels of the type may wait to collect events.
func digestType(t string) bool { return t == TypeSMTP || t == TypeTelegram || t == TypeSlack }

// WithDigestDefaults sets the digest settings of c that the caller left out: wait nil is the default of the
// type, immediate empty the default events the channel subscribes to. c.Events must be normalized already.
func WithDigestDefaults(c Channel, wait *int, immediate []string) Channel {
	switch {
	case wait != nil:
		c.DigestWait = *wait
	case digestType(c.Type):
		c.DigestWait = DefaultDigestWait
	default:
		c.DigestWait = 0
	}
	c.ImmediateEvents = slices.Clone(immediate)
	if len(immediate) == 0 && digestType(c.Type) {
		c.ImmediateEvents = nil
		for _, e := range DefaultImmediateEvents {
			if c.Subscribes(e) {
				c.ImmediateEvents = append(c.ImmediateEvents, e)
			}
		}
	}
	return c
}

// checkDigest checks the digest settings and puts the immediate events in canonical order without repeats.
func checkDigest(c Channel) (Channel, error) {
	if c.DigestWait < 0 || c.DigestWait > MaxDigestWait {
		return c, invalid("the digest wait must be from 0 to 600 seconds")
	}
	if c.Type == TypeWebhook && c.DigestWait != 0 {
		return c, invalid("a webhook sends every event at once: its digest wait must be 0")
	}
	for _, e := range c.ImmediateEvents {
		if !slices.Contains(AllEvents, e) {
			return c, invalid("an immediate event is not one of the events a channel can receive")
		}
		if !c.Subscribes(e) {
			return c, invalid("an immediate event must be one the channel receives")
		}
	}
	var out []string
	for _, e := range AllEvents {
		if slices.Contains(c.ImmediateEvents, e) {
			out = append(out, e)
		}
	}
	c.ImmediateEvents = out
	return c, nil
}
