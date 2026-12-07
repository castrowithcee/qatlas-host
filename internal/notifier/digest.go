package notifier

import "slices"

// digestType tells whether channels of the type may wait to collect events.
func digestType(t string) bool { return t == TypeSMTP || t == TypeTelegram || t == TypeSlack }

// checkImmediate checks the immediate events and puts them in canonical order without repeats.
func checkImmediate(c Channel) (Channel, error) {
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
