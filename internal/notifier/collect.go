package notifier

import (
	"slices"
	"sync"
	"time"
)

// CollectWindow is how long the dispatcher collects: from the first collected event on, for every channel alike.
// Then each channel gets what it collected as one message.
const CollectWindow = 5 * time.Minute

// urgentEvents go out at once on every channel. Every other event is collected by the channels that can.
var urgentEvents = []string{EventRollbackFailed, EventRecoveryFailed, EventChangeTakenBack, EventOOMKilled, EventServiceFailed, EventServiceRecovered,
	EventLoginNewOrigin, EventLoginRoot, EventAdminAdded, EventSSHKeyAdded, EventBackupFailed, EventBackupCheckFailed, EventResourceCritical, EventSecurityAlert, EventBreakInSuspicion, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction}

// Clock is the time of the collection; the clock of the engine is one.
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
	// id is the place of the event in the window it was collected in.
	id int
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

// waits tells whether the channel collects the event instead of sending it at once: a webhook never collects,
// and an urgent event or one the channel chose to get at once is never collected.
func waits(c Channel, event string) bool {
	return digestType(c.Type) && !slices.Contains(urgentEvents, event) && !slices.Contains(c.ImmediateEvents, event)
}

// window is what the dispatcher collects from its first collected event on. events holds every event submitted
// while it is open, so an event a channel did not collect can still settle one it did.
type window struct {
	first   time.Time
	events  []windowEvent
	digests map[string]*digest
}

// windowEvent is an event of the window with the channels that got it at once.
type windowEvent struct {
	ev  Event
	now []string
}

// digest is what one channel collected; ch holds its settings at the last event.
type digest struct {
	ch     Channel
	events []pending
}

// note records ev in the open window and returns its place there, -1 without a window. d.mu is held.
func (d *Dispatcher) note(ev Event, now []Channel) int {
	if d.win == nil {
		return -1
	}
	we := windowEvent{ev: ev}
	for _, c := range now {
		we.now = append(we.now, c.Name)
	}
	d.win.events = append(d.win.events, we)
	return len(d.win.events) - 1
}

// add puts the event into the digest of each channel. d.mu is held and the window is open.
func (d *Dispatcher) add(channels []Channel, p pending) {
	for _, c := range channels {
		g := d.win.digests[c.Name]
		if g == nil {
			g = &digest{}
			d.win.digests[c.Name] = g
		}
		g.ch = c
		g.events = append(g.events, p)
	}
	d.collected++
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// jobs turns the window into one job per channel. Among the events a channel did not get at once, those that
// settled each other are left out and count as delivered; a channel left with nothing gets no job.
func (d *Dispatcher) jobs(w *window) []job {
	var out []job
	for name, g := range w.digests {
		var evs []Event
		var ids []int
		for i, we := range w.events {
			if !slices.Contains(we.now, name) {
				evs, ids = append(evs, we.ev), append(ids, i)
			}
		}
		gone := make([]bool, len(w.events))
		for k, s := range settled(evs) {
			gone[ids[k]] = s
		}
		var keep []pending
		for _, p := range g.events {
			if gone[p.id] {
				p.t.finish(true)
			} else {
				keep = append(keep, p)
			}
		}
		n := len(g.events) - len(keep)
		if len(keep) == 0 {
			d.cfg.Log.Info("collected notifications not sent: they settled each other", "channel", name, "events", n)
			continue
		}
		out = append(out, job{events: keep, channels: []Channel{g.ch}, digest: true, settled: n})
	}
	return out
}

// collect queues the jobs of the window when it is due, until Close.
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
		var fire <-chan time.Time
		if w := d.win; w != nil {
			if due := w.first.Add(CollectWindow); now.Before(due) {
				fire = d.clock.After(due.Sub(now))
			} else {
				d.win = nil
				for _, j := range d.jobs(w) {
					if !d.enqueue(j) {
						finishAll(j.events, false)
					}
				}
			}
		}
		seen := d.collected
		d.mu.Unlock()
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
