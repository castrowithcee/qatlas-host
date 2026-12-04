package notifier

import (
	"strconv"
	"time"
)

// eventOutage is the type of the entry that stands for the paired not-ready and ready events of one stack. It is
// never sent as an event of its own.
const eventOutage = "outage"

// pairOutages replaces, per stack, each not-ready of the monitor with the ready that follows it by one entry
// that stays where the first of its not-ready events was. A stack that went back and forth gets one entry with
// the number and the total duration of its outages. A not-ready of a run, one with a cause, and a not-ready
// that no ready followed stay as they are. The events of ps are not changed.
func pairOutages(ps []pending) []pending {
	type outage struct {
		first int
		n     int
		total time.Duration
	}
	var (
		open    = map[string]int{} // index of the last unpaired monitor not-ready per stack
		outages = map[string]*outage{}
		drop    = make([]bool, len(ps))
	)
	for i, p := range ps {
		switch {
		case p.ev.Type == EventNotReady && p.ev.Run == "" && p.ev.Cause == "" && !p.ev.Since.IsZero():
			open[p.ev.Stack] = i
		case p.ev.Type == EventReady:
			j, ok := open[p.ev.Stack]
			if !ok {
				continue
			}
			delete(open, p.ev.Stack)
			o := outages[p.ev.Stack]
			if o == nil {
				o = &outage{first: j}
				outages[p.ev.Stack] = o
			} else {
				drop[j] = true
			}
			o.n++
			o.total += p.ev.Time.Sub(p.ev.Since)
			drop[i] = true
		}
	}
	out := make([]pending, 0, len(ps))
	for i, p := range ps {
		if o := outages[p.ev.Stack]; o != nil && o.first == i && p.ev.Type == EventNotReady {
			p = pending{ev: Event{Type: eventOutage, Stack: p.ev.Stack}, at: p.at, note: outageNote(p.ev.Since, o.n, o.total)}
		}
		if !drop[i] {
			out = append(out, p)
		}
	}
	return out
}

// outageNote is the text of an entry for n outages of a stack, the first from since, lasting total.
func outageNote(since time.Time, n int, total time.Duration) string {
	d := total.Round(time.Second).String()
	if n == 1 {
		return "briefly not ready from " + utc(since) + ", ready again after " + d
	}
	return "briefly not ready " + strconv.Itoa(n) + " times from " + utc(since) + ", ready again after " + d + " in total"
}
