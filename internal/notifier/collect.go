package notifier

import (
	"slices"
	"sync"
	"time"
)

// MaxDigestAge is the longest a channel collects: it sends its digest this long after the first event it
// collected, even while new events keep coming.
const MaxDigestAge = 5 * time.Minute

// Clock is the time of the digests; the clock of the engine is one.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// pending is one event on its way, with the time it was submitted.
type pending struct {
	ev Event
	at time.Time
	t  *tracker
	// note, if set, is the whole text of a digest entry that stands for several events.
	note string
}

// tracker calls the Delivered function of an event once each of its channels had its try.
type tracker struct {
	mu   sync.Mutex
	left int
	ok   bool
	f    func(delivered bool)
}

func newTracker(f func(bool), channels int) *tracker {
	if f == nil {
		return nil
	}
	return &tracker{left: channels, f: f}
}

// finish records the outcome of one channel; the event counts as delivered when one channel delivered it.
func (t *tracker) finish(ok bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.left--
	t.ok = t.ok || ok
	last, delivered := t.left == 0, t.ok
	t.mu.Unlock()
	if last {
		t.f(delivered)
	}
}

func finishAll(ps []pending, ok bool) {
	for _, p := range ps {
		p.t.finish(ok)
	}
}

// waits tells whether the channel collects the event instead of sending it at once.
func waits(c Channel, event string) bool {
	return c.DigestWait > 0 && !slices.Contains(c.ImmediateEvents, event)
}

// digest is what one channel collected; ch holds its settings at the last event.
type digest struct {
	ch          Channel
	events      []pending
	first, last time.Time
}

// due is when the digest is sent: after the digest wait without a new event, at the latest MaxDigestAge after
// the first one.
func (g *digest) due() time.Time {
	quiet := g.last.Add(time.Duration(g.ch.DigestWait) * time.Second)
	if limit := g.first.Add(MaxDigestAge); limit.Before(quiet) {
		return limit
	}
	return quiet
}

func (g *digest) job() job {
	return job{events: g.events, channels: []Channel{g.ch}, digest: true}
}

// add puts the event into the digest of each channel. d.mu is held.
func (d *Dispatcher) add(channels []Channel, p pending) {
	for _, c := range channels {
		g := d.digests[c.Name]
		if g == nil {
			g = &digest{first: p.at}
			d.digests[c.Name] = g
		}
		g.ch, g.last = c, p.at
		g.events = append(g.events, p)
	}
	d.collected++
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// collect queues each digest when it is due, until Close.
func (d *Dispatcher) collect() {
	defer close(d.collector)
	for {
		d.mu.Lock()
		// This pass sees every event added so far, so an earlier wake-up is spent.
		select {
		case <-d.wake:
		default:
		}
		now := d.clock.Now()
		next, ok := d.flushDue(now)
		seen := d.collected
		d.mu.Unlock()
		var fire <-chan time.Time
		if ok {
			fire = d.clock.After(next.Sub(now))
		}
		if d.cfg.idle != nil {
			d.cfg.idle(seen)
		}
		select {
		case <-d.wake:
		case <-fire:
		case <-d.stop:
			return
		}
	}
}

// flushDue queues the digests that are due at now and returns when the next one is due. d.mu is held.
func (d *Dispatcher) flushDue(now time.Time) (next time.Time, ok bool) {
	for name, g := range d.digests {
		due := g.due()
		if now.Before(due) {
			if !ok || due.Before(next) {
				next, ok = due, true
			}
			continue
		}
		delete(d.digests, name)
		if j := g.job(); !d.enqueue(j) {
			finishAll(j.events, false)
		}
	}
	return next, ok
}
