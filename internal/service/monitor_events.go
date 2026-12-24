package service

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// eventSettle is how long a reading waits after an event, so the events of one change give one reading.
	eventSettle = time.Second
	// eventRetryMin and eventRetryMax bound the wait before the event stream is opened again.
	eventRetryMin = 5 * time.Second
	eventRetryMax = time.Minute
	// oomWindow is how long an oom event counts as the cause of a failure of its container.
	oomWindow = restartWindow
	// maxOOMRecords bounds each kind of record kept by container, well above the containers of a host.
	maxOOMRecords = 8192
	maxEventID    = 128
	projectLabel  = "com.docker.compose.project"
)

// eventReader is the stream of container events the monitor reads; *docker.EventStream implements it.
type eventReader interface {
	Next() (docker.Event, error)
	Close() error
}

// eventSource is the optional part of a Docker that streams container events. Without it the monitor only
// reads every interval.
type eventSource interface {
	Events(ctx context.Context, opts docker.EventOptions) (eventReader, error)
}

func (c engineClient) Events(ctx context.Context, opts docker.EventOptions) (eventReader, error) {
	st, err := c.Client.Events(ctx, opts)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// monitorEvents is what the event stream tells the readings: the own stacks as the last reading found them, the
// recent oom kills and the stops by container ID. The stream and the readings run in separate goroutines.
type monitorEvents struct {
	mu  sync.Mutex
	own map[string]bool // nil until the first reading
	oom map[string]time.Time
	// exits are the last exit codes by container ID: a container in a restart loop may run again when it is read.
	exits map[string]exitRecord
	// stops are the open stops and started the latest starts, see takeStop. opened is when the first stream was open
	// and lost since when there is none, zero while there is.
	stops        map[string]stopRecord
	started      map[string]time.Time
	opened, lost time.Time
}

type exitRecord struct {
	at   time.Time
	code int
}

func (e *monitorEvents) setOwn(dirs map[string]string) {
	own := make(map[string]bool, len(dirs))
	for n := range dirs {
		own[n] = true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.own = own
}

// take records an event and tells whether it calls for a reading. An event is untrusted: only its container
// ID, its action word from a fixed list, its time, its exit code as a number and its project label, as a key, are
// used. A kill alone calls for none: it may be any signal.
func (e *monitorEvents) take(ev docker.Event, now time.Time) bool {
	if !monitoredAction(ev.Action) || ev.ActorID == "" || len(ev.ActorID) > maxEventID {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.own != nil && !e.own[ev.Attributes[projectLabel]] {
		return false
	}
	if ev.Action == "oom" {
		at := ev.Time
		if at.After(now) {
			at = now
		}
		maps.DeleteFunc(e.oom, func(_ string, t time.Time) bool { return now.Sub(t) > oomWindow })
		if e.oom == nil {
			e.oom = map[string]time.Time{}
		}
		if now.Sub(at) <= oomWindow && len(e.oom) < maxOOMRecords {
			e.oom[ev.ActorID] = at
		}
	}
	if ev.Action == "die" {
		e.takeExit(ev, now)
	}
	e.takeStop(ev, now)
	return ev.Action != "kill"
}

func monitoredAction(a string) bool {
	switch a {
	case "start", "die", "oom", "restart", "kill", "stop", "destroy":
		return true
	}
	return strings.HasPrefix(a, "health_status")
}

// cause returns notifier.CauseOOM when the container a failure names is among the failed ones and was killed
// for lack of memory within oomWindow; empty otherwise.
func (e *monitorEvents) cause(now time.Time, cs []docker.Container, failed []string, container string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range cs {
		if at, ok := e.oom[c.ID]; ok && now.Sub(at) <= oomWindow && slices.Contains(failed, c.ID) &&
			maskControl(c.Name) == container {
			return notifier.CauseOOM
		}
	}
	return ""
}

// run reads every interval and, while the Docker streams events, shortly after an event of an own stack, until
// ctx ends. Readings never overlap: they all run here.
func (m *containerMonitor) run(ctx context.Context) {
	defer m.Bundler.drain()
	wake := make(chan struct{}, 1)
	if src, ok := m.Docker.(eventSource); ok {
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.watch(ctx, src, wake)
		}()
		defer func() { <-done }()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.Clock.After(m.Interval):
		case <-wake:
			select {
			case <-ctx.Done():
				return
			case <-m.Clock.After(eventSettle):
			}
			select {
			case <-wake:
			default:
			}
		}
		m.step(ctx)
	}
}

// watch follows the event stream until ctx ends. When it cannot be opened or ends, the readings go on every
// interval and the stream is opened again after a growing wait, from the time of the last event received or, when a
// stop is open, from its begin.
func (m *containerMonitor) watch(ctx context.Context, src eventSource, wake chan<- struct{}) {
	var since time.Time
	delay, down := eventRetryMin, false
	for {
		st, err := src.Events(ctx, docker.EventOptions{Since: m.events.resumeFrom(since)})
		if err == nil {
			m.events.streamOpened(m.Clock.Now())
			if since.IsZero() {
				since = m.Clock.Now()
			}
			var n int
			n, err = m.follow(ctx, st, wake, &since)
			m.events.streamLost(m.Clock.Now())
			if n > 0 {
				delay = eventRetryMin
				if down {
					m.Log.Info("container event stream is back")
				}
				down = false
			}
		}
		if ctx.Err() != nil {
			return
		}
		if !down {
			m.Log.Warn("container event stream unavailable; reading every cycle and retrying", "error", err)
			down = true
		}
		select {
		case <-ctx.Done():
			return
		case <-m.Clock.After(delay):
		}
		delay = min(2*delay, eventRetryMax)
	}
}

// follow reads one stream until it ends and returns how many events it delivered.
func (m *containerMonitor) follow(ctx context.Context, st eventReader, wake chan<- struct{}, since *time.Time) (int, error) {
	stop := context.AfterFunc(ctx, func() { _ = st.Close() })
	defer stop()
	defer func() { _ = st.Close() }()
	for n := 0; ; n++ {
		ev, err := st.Next()
		if err != nil {
			return n, err
		}
		now := m.Clock.Now()
		if t := ev.Time; t.Unix() >= 0 && !t.After(now) && t.After(*since) {
			*since = t
		}
		if m.events.take(ev, now) {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
}
