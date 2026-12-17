package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// evClock is a monitor clock whose timers fire only when the test fires them; it counts the timers by duration.
type evClock struct {
	mu     sync.Mutex
	now    time.Time
	calls  map[time.Duration]int
	timers map[time.Duration][]chan time.Time
}

func (c *evClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *evClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.calls[d]++
	c.timers[d] = append(c.timers[d], ch)
	return ch
}

func (c *evClock) count(d time.Duration) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[d]
}

// fire advances the clock by d and fires every pending timer of d.
func (c *evClock) fire(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for _, ch := range c.timers[d] {
		ch <- c.now
	}
	c.timers[d] = nil
}

// evStream is an event stream the test feeds; a send returns once the monitor took the event.
type evStream struct {
	ch     chan docker.Event
	end    chan error
	closed chan struct{}
	once   sync.Once
}

func newEvStream() *evStream {
	return &evStream{ch: make(chan docker.Event), end: make(chan error, 1), closed: make(chan struct{})}
}

func (s *evStream) Next() (docker.Event, error) {
	select {
	case ev := <-s.ch:
		return ev, nil
	case err := <-s.end:
		return docker.Event{}, err
	case <-s.closed:
		return docker.Event{}, errors.New("closed")
	}
}

func (s *evStream) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}

// evDocker lists like monDocker and opens the queued streams in order; a nil entry or an empty queue refuses.
type evDocker struct {
	*monDocker
	mu      sync.Mutex
	lists   int
	opens   []docker.EventOptions
	streams []*evStream
}

func (d *evDocker) List(context.Context) ([]docker.Container, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lists++
	return d.list, nil
}

func (d *evDocker) Events(_ context.Context, opts docker.EventOptions) (eventReader, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opens = append(d.opens, opts)
	if len(d.streams) == 0 || d.streams[0] == nil {
		if len(d.streams) > 0 {
			d.streams = d.streams[1:]
		}
		return nil, errors.New("engine unreachable")
	}
	s := d.streams[0]
	d.streams = d.streams[1:]
	return s, nil
}

func (d *evDocker) counts() (lists, opens int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lists, len(d.opens)
}

type evRig struct {
	t      *testing.T
	eng    *monEngine
	clock  *evClock
	mon    *containerMonitor
	logs   *lockedBuffer
	mu     sync.Mutex
	events []MonitorEvent
	stop   func()
}

// startEvRig runs a monitor over dock until the test ends; stack web is deployed and own.
func startEvRig(t *testing.T, dock Docker) *evRig {
	t.Helper()
	r := &evRig{t: t, eng: &monEngine{states: map[string]engine.StackState{"web": {Deployed: strings.Repeat("a", 40)}},
		active: map[string]string{}}, logs: &lockedBuffer{},
		clock: &evClock{now: time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC), calls: map[time.Duration]int{},
			timers: map[time.Duration][]chan time.Time{}}}
	r.mon = newContainerMonitor(monitorConfig{
		Docker: dock, Engine: r.eng, Clock: r.clock, Log: slog.New(slog.NewTextHandler(r.logs, nil)),
		StackDirs: func() map[string]string { return map[string]string{"web": "/srv/stacks/web"} },
		Hook: func(ev MonitorEvent) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.events = append(r.events, ev)
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.mon.run(ctx)
	}()
	r.stop = func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the monitor did not end with its context")
		}
	}
	t.Cleanup(r.stop)
	return r
}

func (r *evRig) waitFor(what string, cond func() bool) {
	r.t.Helper()
	deadline := testwait.Deadline(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			r.t.Fatalf("timed out waiting for %s; log: %s", what, r.logs.String())
		}
		time.Sleep(time.Millisecond)
	}
}

// waitTick waits until the run loop waits for its n-th tick, that is after n-1 readings.
func (r *evRig) waitTick(n int) {
	r.t.Helper()
	r.waitFor("the tick", func() bool { return r.clock.count(defaultMonitorInterval) >= n })
}

func (r *evRig) send(s *evStream, ev docker.Event) {
	r.t.Helper()
	select {
	case s.ch <- ev:
	case <-time.After(testwait.Scale(5 * time.Second)):
		r.t.Fatal("the monitor does not read its event stream")
	}
}

func (r *evRig) got() []MonitorEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]MonitorEvent(nil), r.events...)
}

func webEvent(id, action string, at time.Time) docker.Event {
	return docker.Event{Time: at, Type: "container", Action: action, ActorID: id,
		Attributes: map[string]string{projectLabel: "web"}}
}

func exitedApp() *monDocker {
	app := ctr("1", "app")
	app.State, app.Status = "exited", "Exited (137) 1 second ago"
	return &monDocker{list: []docker.Container{app, ctr("2", "db")}}
}

func TestMonitorEventTriggersOneReadingWithoutWaitingForTheTick(t *testing.T) {
	s := newEvStream()
	dock := &evDocker{monDocker: exitedApp(), streams: []*evStream{s}}
	r := startEvRig(t, dock)
	r.waitFor("the stream", func() bool { _, opens := dock.counts(); return opens == 1 })
	r.waitTick(1)
	now := r.clock.Now()
	r.send(s, webEvent("1", "die", now))
	r.waitFor("the settle wait", func() bool { return r.clock.count(eventSettle) == 1 })
	// more events of the same change while the reading settles, then one it ignores to know all were taken
	r.send(s, webEvent("1", "restart", now))
	r.send(s, webEvent("2", "health_status: healthy", now))
	r.send(s, webEvent("1", "exec_start: sh", now))
	r.clock.fire(eventSettle)
	r.waitTick(2)
	time.Sleep(50 * time.Millisecond)
	if lists, _ := dock.counts(); lists != 1 || r.clock.count(eventSettle) != 1 {
		t.Fatalf("readings = %d, settle waits = %d, want one each", lists, r.clock.count(eventSettle))
	}
	evs := r.got()
	if len(evs) != 1 || evs[0].Kind != engine.FailureExited || evs[0].Container != "web-app-1" || evs[0].Cause != "" {
		t.Fatalf("events = %+v", evs)
	}
	// an event of a foreign stack, or with an action outside the list, causes no reading
	r.send(s, docker.Event{Time: now, Action: "die", ActorID: "9", Attributes: map[string]string{projectLabel: "other"}})
	r.send(s, webEvent("1", "attach", now))
	r.send(s, webEvent("1", "exec_start: sh", now))
	if r.clock.count(eventSettle) != 1 {
		t.Fatal("an event outside the own stacks or the action list woke the monitor")
	}
}

func TestMonitorStreamLossFallsBackToTheTickAndResumesSinceTheLastEvent(t *testing.T) {
	first, second := newEvStream(), newEvStream()
	dock := &evDocker{monDocker: exitedApp(), streams: []*evStream{nil, first, second}}
	r := startEvRig(t, dock)
	// the stream cannot be opened: the readings go on with the tick
	r.waitTick(1)
	r.waitFor("the retry wait", func() bool { return r.clock.count(eventRetryMin) == 1 })
	r.clock.fire(defaultMonitorInterval)
	r.waitTick(2)
	if lists, _ := dock.counts(); lists != 1 || len(r.got()) != 1 {
		t.Fatalf("readings = %d, events = %+v", lists, r.got())
	}
	r.clock.fire(eventRetryMin)
	r.waitFor("the second open", func() bool { _, opens := dock.counts(); return opens == 2 })
	opened := r.clock.Now()
	at := opened.Add(-time.Second)
	// the monitor takes the open time from the clock after Events returns, so move the clock only once it reads
	r.send(first, webEvent("1", "exec_start", time.Time{}))
	r.clock.fire(2 * time.Second) // nobody waits for it; it only moves the clock
	r.send(first, webEvent("1", "start", opened.Add(time.Second)))
	r.waitFor("the settle wait", func() bool { return r.clock.count(eventSettle) == 1 })
	r.clock.fire(eventSettle)
	r.waitTick(3)
	first.end <- io.EOF
	r.waitFor("the retry wait", func() bool { return r.clock.count(eventRetryMin) == 2 })
	r.clock.fire(eventRetryMin)
	r.waitFor("the third open", func() bool { _, opens := dock.counts(); return opens == 3 })
	dock.mu.Lock()
	opens := dock.opens
	dock.mu.Unlock()
	if !opens[0].Since.IsZero() || !opens[1].Since.IsZero() || !opens[2].Since.Equal(opened.Add(time.Second)) {
		t.Fatalf("since = %v, %v, %v; want zero, zero and %v (not %v)", opens[0].Since, opens[1].Since, opens[2].Since,
			opened.Add(time.Second), at)
	}
	r.send(second, webEvent("1", "die", r.clock.Now()))
	r.waitFor("a reading after the new stream's event", func() bool { return r.clock.count(eventSettle) == 2 })
	if n := strings.Count(r.logs.String(), "container event stream unavailable"); n != 2 {
		t.Fatalf("stream loss logged %d times, want once per loss: %s", n, r.logs.String())
	}
}

func TestMonitorOOMEventIsTheCauseOfTheFailure(t *testing.T) {
	s := newEvStream()
	dock := &evDocker{monDocker: exitedApp(), streams: []*evStream{s}}
	r := startEvRig(t, dock)
	r.waitFor("the stream", func() bool { _, opens := dock.counts(); return opens == 1 })
	r.waitTick(1)
	now := r.clock.Now()
	r.send(s, webEvent("1", "oom", now))
	r.send(s, webEvent("1", "die", now))
	r.waitFor("the settle wait", func() bool { return r.clock.count(eventSettle) == 1 })
	r.clock.fire(eventSettle)
	r.waitTick(2)
	evs := r.got()
	if len(evs) != 1 || evs[0].Kind != engine.FailureExited || evs[0].Cause != notifier.CauseOOM {
		t.Fatalf("events = %+v", evs)
	}
	var log lockedBuffer
	logMonitorEvent(slog.New(slog.NewTextHandler(&log, nil)), evs[0])
	if !strings.Contains(log.String(), "cause=oom") {
		t.Fatalf("log = %s", log.String())
	}
}

func TestMonitorEventsKeepOnlyRecentOOMOfTheFailedContainer(t *testing.T) {
	now := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	var e monitorEvents
	app, db := ctr("1", "app"), ctr("2", "db")
	cs := []docker.Container{app, db}
	if !e.take(webEvent("2", "oom", now), now) || e.take(webEvent(strings.Repeat("f", maxEventID+1), "oom", now), now) {
		t.Fatal("take accepted or refused the wrong events")
	}
	if got := e.cause(now, cs, []string{"1"}, "web-app-1"); got != "" {
		t.Fatalf("an oom of another container is the cause: %q", got)
	}
	e.take(webEvent("1", "oom", now.Add(-oomWindow-time.Second)), now)
	if got := e.cause(now, cs, []string{"1"}, "web-app-1"); got != "" {
		t.Fatalf("an old oom is the cause: %q", got)
	}
	e.take(webEvent("1", "oom", now.Add(time.Hour)), now)
	if got := e.cause(now, cs, []string{"1"}, "web-app-1"); got != notifier.CauseOOM {
		t.Fatalf("cause = %q", got)
	}
	if got := e.cause(now, cs, []string{"2"}, "web-db-1"); got != notifier.CauseOOM {
		t.Fatalf("db cause = %q", got)
	}
	e.setOwn(map[string]string{"other": "/srv/stacks/other"})
	if e.take(webEvent("1", "die", now), now) {
		t.Fatal("an event of a stack that is not own was taken")
	}
}

func TestMonitorWithoutEventsReadsOnlyEveryInterval(t *testing.T) {
	dock := &evDocker{monDocker: exitedApp()}
	r := startEvRig(t, struct{ Docker }{dock})
	r.waitTick(1)
	r.clock.fire(defaultMonitorInterval)
	r.waitTick(2)
	time.Sleep(20 * time.Millisecond)
	lists, opens := dock.counts()
	if lists != 1 || opens != 0 || r.clock.count(eventSettle) != 0 || r.clock.count(eventRetryMin) != 0 {
		t.Fatalf("readings = %d, opens = %d", lists, opens)
	}
	if evs := r.got(); len(evs) != 1 || evs[0].Kind != engine.FailureExited {
		t.Fatalf("events = %+v", evs)
	}
}
