package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

// Sender delivers one message over one channel; *notify.Sender of the kit is one.
type Sender interface {
	Send(ctx context.Context, ch kitnotify.Channel, m kitnotify.Message) error
}

// Defaults of a Dispatcher.
const (
	// DefaultQueue has room for one event of each stack of a host with thousands, when all of them fail at once.
	DefaultQueue   = 4096
	DefaultTimeout = 3 * time.Minute
	DefaultGrace   = 30 * time.Second
)

// DispatchConfig is what NewDispatcher needs.
type DispatchConfig struct {
	Sender Sender
	// Channels returns the channels as set now.
	Channels func() ([]Channel, error)
	Creds    CredentialReader
	Log      *slog.Logger
	// Clock times the collection; nil means the system clock.
	Clock Clock
	// Queue is how many deliveries may wait; zero means DefaultQueue. A full queue drops the delivery.
	Queue int
	// Timeout bounds one delivery to all its channels; zero means DefaultTimeout.
	Timeout time.Duration
	// Grace is how long Close lets the queue and the digests it sends drain before it cancels the deliveries;
	// zero means DefaultGrace.
	Grace time.Duration
	// RunLog, if set, is called from the delivery goroutine with the run of an event and a line about a
	// failed delivery. Events without a run do not call it; its failure is its own business.
	RunLog func(run, text string)
	// Host is the name of this host in the HTML table of an email; empty means the name the system reports.
	Host string
	// DisplayName, if set, returns the display name of the host. It is called for every delivery, so a change
	// applies without a restart; it returns "" when there is none or it cannot be read.
	DisplayName func() string
	// Logos holds the logos of the channels; nil means none, and an email goes out without a logo.
	Logos *Logos

	// idle, when set, is told the number of collecting submits the digest goroutine has seen each time it
	// starts to wait. Tests only.
	idle func(collected int)
}

// job is one delivery: an event to the channels that send it at once, or the digest of one channel with the
// number of its events that settled each other and were left out.
type job struct {
	events   []pending
	channels []Channel
	digest   bool
	settled  int
}

// Dispatcher delivers events in its own goroutine, so a slow or broken channel never holds the caller. An urgent
// event goes out at once; every other one is collected for CollectWindow by each channel that can, and sent as
// one message without the events that settled each other (see collect.go and settle.go). A webhook gets every
// event at once. A failed delivery is logged and never retried beyond the kit's own retries.
type Dispatcher struct {
	cfg       DispatchConfig
	clock     Clock
	queue     chan job
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	wake      chan struct{}
	stop      chan struct{}
	collector chan struct{}
	closeOnce sync.Once

	mu        sync.Mutex
	closed    bool
	win       *window
	collected int
}

// NewDispatcher starts the delivery and digest goroutines; Close stops them.
func NewDispatcher(cfg DispatchConfig) *Dispatcher {
	if cfg.Queue <= 0 {
		cfg.Queue = DefaultQueue
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Grace <= 0 {
		cfg.Grace = DefaultGrace
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Host == "" {
		cfg.Host, _ = os.Hostname()
	}
	d := &Dispatcher{cfg: cfg, clock: cfg.Clock, queue: make(chan job, cfg.Queue), done: make(chan struct{}),
		wake: make(chan struct{}, 1), stop: make(chan struct{}), collector: make(chan struct{})}
	if d.clock == nil {
		d.clock = realClock{}
	}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	go d.work()
	go d.collect()
	return d
}

// Submit hands the event to the channels that selected it and returns at once: a channel that waits collects
// it, every other one gets it queued. While a collection is open, it also notes the event, so it can settle a
// collected one even when no channel collects it. It tells whether the event was taken: false when no channel selected it,
// the settings cannot be read, the queue is full for an event no channel collects or the dispatcher is closed.
// When it returns true, ev.Delivered is called once every channel had its try.
func (d *Dispatcher) Submit(ev Event) bool {
	list, err := d.cfg.Channels()
	if err != nil {
		d.cfg.Log.Warn("notification not sent: the channel settings cannot be read", "event", ev.Type, "stack", ev.Stack)
		return false
	}
	now, later := route(list, ev)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false
	}
	at := d.clock.Now()
	if len(later) > 0 && d.win == nil {
		d.win = &window{first: at, digests: map[string]*digest{}}
	}
	id := d.note(ev, now)
	if len(now)+len(later) == 0 {
		return false
	}
	p := pending{ev: ev, at: at, t: newTracker(ev.Delivered, len(now)+len(later)), id: id}
	if len(now) > 0 && !d.enqueue(job{events: []pending{p}, channels: now}) {
		if len(later) == 0 {
			return false
		}
		for range now {
			p.t.finish(false)
		}
	}
	if len(later) > 0 {
		d.add(later, p)
	}
	return true
}

// route splits the channels into those that get the event at once and those that collect it. The report is no
// selectable event: the setting of the channel decides, and it is never collected.
func route(list []Channel, ev Event) (now, later []Channel) {
	for _, c := range list {
		switch {
		case ev.Type == EventSecurityReport:
			if ev.Report != nil && c.Report == ev.Report.Period {
				now = append(now, c)
			}
		case !c.Subscribes(ev.Type):
		case !ev.Urgent && waits(c, ev.Type):
			later = append(later, c)
		default:
			now = append(now, c)
		}
	}
	return now, later
}

// enqueue hands a job to the delivery goroutine; a full queue drops it with a warning. d.mu is held.
func (d *Dispatcher) enqueue(j job) bool {
	select {
	case d.queue <- j:
		return true
	default:
	}
	attrs := eventAttrs(j.events)
	if j.digest {
		attrs = append([]any{"channel", j.channels[0].Name}, attrs...)
	}
	d.cfg.Log.Warn("notification dropped: the queue is full", attrs...)
	return false
}

// Close stops taking events, queues the open collection at once, gives the queue the grace time to leave and
// then cancels what is left.
func (d *Dispatcher) Close() {
	d.closeOnce.Do(func() {
		grace, cancel := context.WithTimeout(context.Background(), d.cfg.Grace)
		defer cancel()
		context.AfterFunc(grace, d.cancel)
		d.mu.Lock()
		d.closed = true
		var open []job
		if d.win != nil {
			open = d.jobs(d.win)
			d.win = nil
		}
		d.mu.Unlock()
		close(d.stop)
		<-d.collector
		for _, j := range open {
			// Blocking is bounded: once the grace time ends, the worker fails what is left at once.
			d.queue <- j
		}
		close(d.queue)
		<-d.done
	})
}

func (d *Dispatcher) work() {
	defer close(d.done)
	for j := range d.queue {
		if j.digest {
			d.deliverDigest(j)
		} else {
			d.deliver(j)
		}
	}
}

// deliver sends one event to its channels side by side, so one that hangs does not delay the others.
func (d *Dispatcher) deliver(j job) {
	ctx, cancel := context.WithTimeout(d.ctx, d.cfg.Timeout)
	defer cancel()
	var wg sync.WaitGroup
	for _, c := range j.channels {
		wg.Go(func() { d.send(ctx, c, j.events, 0) })
	}
	wg.Wait()
}

// deliverDigest sends what a channel collected with its settings as they are now: a channel removed meanwhile
// drops it, and the events it no longer selects are left out.
func (d *Dispatcher) deliverDigest(j job) {
	name := j.channels[0].Name
	list, err := d.cfg.Channels()
	i := slices.IndexFunc(list, func(c Channel) bool { return c.Name == name })
	switch {
	case err != nil:
		d.cfg.Log.Warn("collected notifications dropped: the channel settings cannot be read", "channel", name, "events", len(j.events))
	case i < 0:
		d.cfg.Log.Info("collected notifications dropped: the channel was removed", "channel", name, "events", len(j.events))
	}
	if err != nil || i < 0 {
		finishAll(j.events, false)
		return
	}
	c := list[i]
	var keep []pending
	for _, p := range j.events {
		if c.Subscribes(p.ev.Type) {
			keep = append(keep, p)
		} else {
			p.t.finish(false)
		}
	}
	if len(keep) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(d.ctx, d.cfg.Timeout)
	defer cancel()
	d.send(ctx, c, keep, j.settled)
}

// messageFor is the message of the events for the channel: one event as it is, several, or one with others that
// settled, as the table of a digest.
// An email also gets an HTML version with the table, left out when the template fails.
func messageFor(c Channel, ps []pending, settled int, host string, logo []byte) kitnotify.Message {
	name := nameOf(ps)
	var m kitnotify.Message
	var shown int
	digest := len(ps) > 1 || settled > 0
	lead := ""
	if name != "" {
		lead = hostLine(name, host)
	}
	switch {
	case digest:
		m, shown = digestCut(ps, settled, lead)
	case c.SendLogs:
		m = MessageWithLogs(ps[0].ev)
	default:
		m = WithHostLine(Message(ps[0].ev), ps[0].ev)
	}
	look := lookOf(c, len(logo) > 0)
	switch {
	case c.Type != TypeSMTP:
	case !digest && ps[0].ev.Type == EventSecurityReport:
		m.HTML = reportHTML(m, ps[0].ev, look)
	case digest:
		m.HTML = digestHTML(m, ps, shown, settled, host, name, look)
	default:
		m.HTML = eventHTML(m, ps[0], host, name, look)
	}
	// The kit refuses images without HTML, so a logo goes only with the HTML that shows it.
	if m.HTML != "" && len(logo) > 0 {
		m.Images = []kitnotify.Image{{ID: LogoID, Data: logo}}
	}
	return m
}

// eventAttrs are the log attributes of the events of a delivery.
func eventAttrs(ps []pending) []any {
	if len(ps) == 1 {
		ev := ps[0].ev
		return []any{"event", ev.Type, "stack", ev.Stack, "run", ev.Run}
	}
	return []any{"events", len(ps)}
}

func (d *Dispatcher) send(ctx context.Context, c Channel, ps []pending, settled int) {
	attrs := append([]any{"channel", c.Name}, eventAttrs(ps)...)
	delivered := false
	defer func() { finishAll(ps, delivered) }()
	defer func() {
		if p := recover(); p != nil {
			d.cfg.Log.Error("notification not delivered: the sender panicked", append(attrs, "panic", fmt.Sprint(p))...)
		}
	}()
	logo, lerr := d.cfg.Logos.For(c)
	if lerr != nil {
		d.cfg.Log.Warn("the logo of the channel is not used", append(attrs, "error", lerr.Error())...)
	}
	err := Send(ctx, d.cfg.Sender, d.cfg.Creds, c, messageFor(c, d.named(ps), settled, d.cfg.Host, logo))
	if err != nil {
		d.cfg.Log.Warn("notification not delivered", append(attrs, "code", ErrorCode(err), "error", err.Error())...)
		d.logRuns(ps, fmt.Sprintf("notification to channel %s not delivered: %s: %s", c.Name, ErrorCode(err), err.Error()))
		return
	}
	delivered = true
	d.cfg.Log.Info("notification delivered", attrs...)
}

// logRuns writes the line into the log of each run among the events, once per run.
func (d *Dispatcher) logRuns(ps []pending, text string) {
	if d.cfg.RunLog == nil {
		return
	}
	var runs []string
	for _, p := range ps {
		if p.ev.Run != "" && !slices.Contains(runs, p.ev.Run) {
			runs = append(runs, p.ev.Run)
			d.cfg.RunLog(p.ev.Run, text)
		}
	}
}

// Send delivers a message over a channel, reading its credentials first. A failure of the kit is an
// *kitnotify.Error, already redacted.
func Send(ctx context.Context, s Sender, creds CredentialReader, c Channel, m kitnotify.Message) error {
	ch, err := Kit(c, creds)
	if err != nil {
		return err
	}
	return s.Send(ctx, ch, m)
}

// ErrorCode is the code of a failure of the kit; "runtime" for any other error.
func ErrorCode(err error) string {
	var ke *kitnotify.Error
	if errors.As(err, &ke) {
		return string(ke.Code)
	}
	return "runtime"
}

// named returns the events with the display name of the host set, read now. The events of the caller are not changed.
func (d *Dispatcher) named(ps []pending) []pending {
	if d.cfg.DisplayName == nil {
		return ps
	}
	name := d.cfg.DisplayName()
	if name == "" {
		return ps
	}
	out := slices.Clone(ps)
	for i := range out {
		out[i].ev.DisplayName, out[i].ev.HostName = name, d.cfg.Host
	}
	return out
}

// nameOf is the display name the events carry; all of them carry the same one.
func nameOf(ps []pending) string {
	if len(ps) == 0 {
		return ""
	}
	return ps[0].ev.DisplayName
}
