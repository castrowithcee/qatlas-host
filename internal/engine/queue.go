package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// Product waits between two runs, see Gap.
const (
	// DefaultGapMin is the window of the pressure average avg10: after it the load the run before left behind,
	// a migration or a cache warm-up after its check, shows in the values the next run is judged by.
	DefaultGapMin = 10 * time.Second
	// DefaultGapMax ends the wait on a host that does not calm down: a host still busy a quarter of an hour after
	// a run is busy for other reasons, and a longer wait would hold a window or a commit for hours.
	DefaultGapMax = 15 * time.Minute
	// gapLook is how often the load is read again while a run waits for it; the pressure averages move in ten
	// seconds.
	gapLook = 10 * time.Second
)

// errNotBegun is the error of a run that waited for its turn and must not begin: the engine closes, or the
// caller's condition answered false.
var errNotBegun = errors.New("the run did not begin")

// Gap is the wait before a run that follows another run of the same queue. The readiness of the run before
// needs no wait of its own: a run ends only after its check, with its HTTP check green or ready_within over.
type Gap struct {
	// Min is the least time after the end of the run before; Max the most, after which the run begins even on a
	// busy host, with a note in the logs. Max below Min counts as Min.
	Min, Max time.Duration
	// Busy says why the host is not calm yet, empty when it is; nil reads no load.
	Busy func() string
}

// HostGap is the gap of a deploy service: min and max, the product values where zero, and the load of the
// host read from /proc. The load is the host's, so the gap also keeps the services of several engines apart.
func HostGap(min, max time.Duration) Gap {
	if min <= 0 {
		min = DefaultGapMin
	}
	if max <= 0 {
		max = DefaultGapMax
	}
	return Gap{Min: min, Max: max, Busy: procBusy("/proc")}
}

// Queue lets the runs of the engines that share it run one after another, the engines of one deploy service.
// A run takes a ticket when it is started; it begins once it is first in line, no run is running and the gap
// after the run before is over. The rollback of an update under observation and a return join at once: they
// belong to their stack's own run and never wait behind others, but the runs in line wait for them. A nil
// Queue lets every run begin at once.
type Queue struct {
	gap   Gap
	clock Clock
	log   *slog.Logger

	mu      sync.Mutex
	line    []*ticket
	running int
	ended   time.Time     // end of the last run, zero before the first
	changed chan struct{} // closed and replaced whenever the first in line, running or ended change
}

// ticket is the place of one run in the line.
type ticket struct{ stack string }

// NewQueue returns an empty queue; a nil clock or log means the system clock and no log.
func NewQueue(gap Gap, clock Clock, log *slog.Logger) *Queue {
	if clock == nil {
		clock = realClock{}
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	gap.Max = max(gap.Max, gap.Min)
	return &Queue{gap: gap, clock: clock, log: log, changed: make(chan struct{})}
}

// enqueue puts a run of the stack at the end of the line.
func (q *Queue) enqueue(stack string) *ticket {
	if q == nil {
		return nil
	}
	t := &ticket{stack: stack}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.line = append(q.line, t)
	return t
}

// join lets a run begin at once, without a ticket.
func (q *Queue) join() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.running++
	q.signal()
}

// leave ends a run that began, by wait or join.
func (q *Queue) leave() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.running--
	q.ended = q.clock.Now()
	q.signal()
}

// signal wakes every waiter; the caller holds mu.
func (q *Queue) signal() {
	close(q.changed)
	q.changed = make(chan struct{})
}

// drop takes t out of the line.
func (q *Queue) drop(t *ticket) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.line = slices.DeleteFunc(q.line, func(x *ticket) bool { return x == t })
	q.signal()
}

// gapLeft says why a run may not begin yet after the run before, empty when it may, and how long until the next
// look. busy is the load text when the run waits for the load. maxed says the longest wait ended a load wait.
func (q *Queue) gapLeft(ended time.Time) (why, busy string, next time.Duration, maxed bool) {
	if ended.IsZero() {
		return "", "", 0, false
	}
	since := q.clock.Now().Sub(ended)
	if since < q.gap.Min {
		return "the gap after the run before", "", q.gap.Min - since, false
	}
	if q.gap.Busy == nil {
		return "", "", 0, false
	}
	b := q.gap.Busy()
	switch {
	case b == "":
		return "", "", 0, false
	case since >= q.gap.Max:
		return "", b, 0, true
	}
	return "the host load", b, min(gapLook, q.gap.Max-since), false
}

// look is what one look at the queue found for a ticket.
type look struct {
	begun bool
	// why the run may not begin yet, busy the load text when it was read, maxed that the longest wait ended a
	// load wait, next the time until the next look (zero: until the queue changes).
	why, busy string
	maxed     bool
	next      time.Duration
	changed   <-chan struct{}
}

// tryBegin begins t when it is first in line, nothing runs and the gap is over.
func (q *Queue) tryBegin(t *ticket) look {
	for {
		q.mu.Lock()
		first, running, ended, changed := len(q.line) > 0 && q.line[0] == t, q.running, q.ended, q.changed
		q.mu.Unlock()
		if !first || running > 0 {
			return look{why: "the run before", changed: changed}
		}
		// Read without mu, since the load comes from files; a change meanwhile makes the next pass look again.
		why, busy, next, maxed := q.gapLeft(ended)
		if why != "" {
			return look{why: why, busy: busy, next: next, changed: changed}
		}
		q.mu.Lock()
		if q.changed == changed {
			q.line = q.line[1:]
			q.running++
			q.signal()
			q.mu.Unlock()
			return look{begun: true, busy: busy, maxed: maxed}
		}
		q.mu.Unlock()
	}
}

// wait blocks until t begins and returns what the run waited for, empty when it began at once. Once it has to
// wait it asks proceed, when set, before every further look and gives up when it answers false; it also gives
// up when ctx ends. A run that gave up has left the line and returns errNotBegun.
func (q *Queue) wait(ctx context.Context, t *ticket, proceed func() bool) (string, error) {
	if q == nil {
		return "", nil
	}
	start := q.clock.Now()
	var whys []string
	var busy string
	for {
		if ctx.Err() != nil || (len(whys) > 0 && proceed != nil && !proceed()) {
			q.drop(t)
			return "", errNotBegun
		}
		l := q.tryBegin(t)
		if l.begun {
			return q.waited(t.stack, start, whys, busy, l), nil
		}
		if l.busy != "" {
			busy = l.busy
		}
		if !slices.Contains(whys, l.why) {
			whys = append(whys, l.why)
		}
		var next <-chan time.Time
		if l.next > 0 {
			next = q.clock.After(l.next)
		}
		select {
		case <-l.changed:
		case <-next:
		case <-ctx.Done():
		}
	}
}

// waited is the text of a wait for the run log, also logged in the service log; empty when there was none.
func (q *Queue) waited(stack string, start time.Time, whys []string, busy string, l look) string {
	if len(whys) == 0 {
		return ""
	}
	d := q.clock.Now().Sub(start).Round(time.Second)
	text := "waited " + d.String() + " for " + strings.Join(whys, ", ")
	if busy != "" {
		text += " (" + busy + ")"
	}
	if l.maxed {
		text += fmt.Sprintf("; the longest wait of %s after the run before is over, so the run begins on a busy host (%s)",
			q.gap.Max, l.busy)
	}
	q.log.Info("run waited for its turn", "stack", stack, "waited", d, "reason", strings.Join(whys, ", "),
		"load", busy, "longest_wait_over", l.maxed)
	return text
}
