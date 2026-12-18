package notifier_test

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// stepClock is a clock that moves only when the test advances it.
type stepClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []stepWaiter
}

type stepWaiter struct {
	at time.Time
	ch chan time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.waiters = append(c.waiters, stepWaiter{c.now.Add(d), ch})
	return ch
}

func (c *stepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	keep := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(c.now) {
			keep = append(keep, w)
		} else {
			w.ch <- c.now
		}
	}
	c.waiters = keep
}

// chatSender records the messages per channel address, of any channel type.
type chatSender struct {
	mu    sync.Mutex
	got   map[string][]kitnotify.Message
	fail  bool
	block chan struct{}
}

func (s *chatSender) Send(ctx context.Context, ch kitnotify.Channel, m kitnotify.Message) error {
	if s.block != nil {
		select {
		case <-s.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	url := ""
	switch c := ch.(type) {
	case kitnotify.Slack:
		url = c.URL
	case kitnotify.Webhook:
		url = c.URL
	case kitnotify.SMTP:
		url = "smtp://" + c.Host
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return &kitnotify.Error{Code: "unreachable", Message: "the receiver is not reachable"}
	}
	if s.got == nil {
		s.got = map[string][]kitnotify.Message{}
	}
	s.got[url] = append(s.got[url], m)
	return nil
}

func (s *chatSender) messages(channel string) []kitnotify.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got["https://hooks.example.test/"+channel])
}

// collectRig is a dispatcher over a step clock whose channels the test can change.
type collectRig struct {
	// name is the display name of the host the dispatcher reads at every delivery.
	name      atomicString
	t         *testing.T
	clock     *stepClock
	send      *chatSender
	d         *notifier.Dispatcher
	logs      *lockedBuffer
	mu        sync.Mutex
	list      []notifier.Channel
	seen      atomic.Int64
	collected int64
}

var digestStart = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func newCollectRig(t *testing.T, s *chatSender, list ...notifier.Channel) *collectRig {
	t.Helper()
	return newCollectRigLogos(t, s, nil, list...)
}

// newCollectRigLogos is newCollectRig with the logos the dispatcher attaches to its emails.
func newCollectRigLogos(t *testing.T, s *chatSender, logos *notifier.Logos, list ...notifier.Channel) *collectRig {
	t.Helper()
	r := &collectRig{t: t, clock: &stepClock{now: digestStart}, send: s, list: list, logs: &lockedBuffer{}}
	store := creds{}
	for _, c := range list {
		store[notifier.SecretName(c.Name)] = "https://hooks.example.test/" + c.Name
		store[notifier.KeyName(c.Name)] = demoKey
	}
	cfg := notifier.DispatchConfig{Sender: s, Channels: r.channels, Creds: store, Clock: r.clock,
		Log: slog.New(slog.NewTextHandler(r.logs, nil)), Grace: 50 * time.Millisecond, Host: "qhost-demo.example.test", Logos: logos}
	notifier.SetIdle(&cfg, func(n int) { r.seen.Store(int64(n)) })
	cfg.DisplayName = func() string { return r.name.Load() }
	r.d = notifier.NewDispatcher(cfg)
	t.Cleanup(r.d.Close)
	return r
}

func (r *collectRig) channels() ([]notifier.Channel, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list), nil
}

func (r *collectRig) remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = slices.DeleteFunc(r.list, func(c notifier.Channel) bool { return c.Name == name })
}

// collect submits an event a channel collects and waits until the collecting goroutine waits with it, so the
// next advance of the clock reaches its timer.
func (r *collectRig) collect(ev notifier.Event) {
	r.t.Helper()
	if !r.d.Submit(ev) {
		r.t.Fatalf("event %s not taken", ev.Type)
	}
	r.collected++
	waitFor(r.t, func() bool { return r.seen.Load() == r.collected }, "the digest goroutine to see the event")
}

func waitFor(t *testing.T, ok func() bool, what string) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain for %s", what)
		}
	}
}

// awaitMessages waits until the channel got n messages.
func (r *collectRig) awaitMessages(channel string, n int) []kitnotify.Message {
	r.t.Helper()
	waitFor(r.t, func() bool { return len(r.send.messages(channel)) >= n }, fmt.Sprintf("%d messages to %s", n, channel))
	return r.send.messages(channel)
}

func slack(name string, immediate ...string) notifier.Channel {
	return notifier.Channel{Name: name, Type: notifier.TypeSlack, Events: notifier.AllEvents, ImmediateEvents: immediate}
}

func TestUrgentEventsGoAtOnceAndTheRestExactlyFiveMinutesAfterTheFirst(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(time.Minute)
	for _, typ := range []string{notifier.EventRollbackFailed, notifier.EventRecoveryFailed} {
		if !r.d.Submit(notifier.Event{Type: typ, Stack: "db", Run: "r2"}) {
			t.Fatalf("%s not taken", typ)
		}
	}
	if got := r.awaitMessages("chat", 2); got[0].Event != notifier.EventRollbackFailed || got[1].Event != notifier.EventRecoveryFailed {
		t.Fatalf("urgent messages = %+v", got)
	}
	r.clock.Advance(time.Minute)
	r.collect(notifier.Event{Type: notifier.EventSucceeded, Stack: "web", Run: "r3"})
	r.clock.Advance(2*time.Minute + 59*time.Second)
	if got := r.send.messages("chat"); len(got) != 2 {
		t.Fatalf("sent before the five minutes ended: %+v", got[2:])
	}
	r.clock.Advance(time.Second)
	m := r.awaitMessages("chat", 3)[2]
	want := "Subject | State | Time\n" +
		"container web-app-1 of stack web | has exited | 2026-03-01T10:00:00Z\n" +
		"stack web | deployed, run r3 | 2026-03-01T10:02:00Z"
	if m.Subject != "Summary of 2 events" || m.Text != want || m.JSON != nil {
		t.Fatalf("digest = %q / %q / %s", m.Subject, m.Text, m.JSON)
	}
}

func TestEventsThatKeepComingDoNotDelayTheCollection(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	for i := range 10 {
		if i > 0 {
			r.clock.Advance(30 * time.Second)
		}
		r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: fmt.Sprintf("web-app-%d", i)})
	}
	r.clock.Advance(30 * time.Second)
	m := r.awaitMessages("chat", 1)[0]
	if m.Subject != "Summary of 10 events" || strings.Count(m.Text, "2026-03-01T") != 10 {
		t.Fatalf("message = %q / %q", m.Subject, m.Text)
	}
	// A new collection starts; the failure it would settle was in the last one, so the recovery stays.
	r.collect(notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(notifier.CollectWindow)
	if got := r.awaitMessages("chat", 2); got[1].Subject != "Stack web: Container web-app-1 recovered" {
		t.Fatalf("second message = %q", got[1].Subject)
	}
}

func TestEventsThatSettleEachOtherDropOut(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	for _, ev := range []notifier.Event{
		{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"},
		{Type: notifier.EventNotReady, Stack: "db"},
		{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-2"},
		{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"},
		{Type: notifier.EventReady, Stack: "db"},
	} {
		r.collect(ev)
		r.clock.Advance(10 * time.Second)
	}
	r.clock.Advance(notifier.CollectWindow)
	m := r.awaitMessages("chat", 1)[0]
	want := "Subject | State | Time\n" +
		"container web-app-2 of stack web | has exited | 2026-03-01T10:00:20Z\n\n" +
		"Left out: 4 events that settled within the collection time, such as a container that failed and runs again."
	if m.Subject != "Summary of 1 event" || m.Text != want {
		t.Fatalf("digest = %q / %q", m.Subject, m.Text)
	}
}

func TestACollectionThatSettlesCompletelySendsNothing(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	var calls atomic.Int32
	r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: "web", Delivered: func(ok bool) {
		if ok {
			calls.Add(1)
		}
	}})
	r.collect(notifier.Event{Type: notifier.EventReady, Stack: "web"})
	r.clock.Advance(notifier.CollectWindow)
	waitFor(t, func() bool { return strings.Contains(r.logs.String(), "they settled each other") }, "the collection to end")
	r.d.Close()
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("sent %+v", got)
	}
	if calls.Load() != 1 {
		t.Fatalf("a settled event counts as delivered: %d calls", calls.Load())
	}
}

func TestAnEventNoChannelCollectsStillSettlesOne(t *testing.T) {
	hook := notifier.Channel{Name: "hook", Type: notifier.TypeWebhook, Events: notifier.AllEvents}
	chat := notifier.Channel{Name: "chat", Type: notifier.TypeSlack, Events: []string{notifier.EventContainerFailed}}
	r := newCollectRig(t, &chatSender{}, hook, chat)
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	if !r.d.Submit(notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"}) {
		t.Fatal("recovery not taken")
	}
	r.awaitMessages("hook", 2)
	r.d.Close()
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("chat got %+v", got)
	}
}

func TestAnEventAChannelGotAtOnceSettlesNothingThere(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", notifier.EventContainerFailed))
	r.collect(notifier.Event{Type: notifier.EventSucceeded, Stack: "db", Run: "r1"})
	if !r.d.Submit(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"}) {
		t.Fatal("failure not taken")
	}
	r.collect(notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.d.Close()
	got := r.send.messages("chat")
	if len(got) != 2 || got[0].Event != notifier.EventContainerFailed || got[1].Subject != "Summary of 2 events" ||
		!strings.Contains(got[1].Text, "| fine again |") {
		t.Fatalf("messages = %+v", got)
	}
}

func TestASingleCollectedEventIsSentAsItsOwnMessage(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	ev := notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r9", Commit: "0123456789abcdef", Error: "boom"}
	r.collect(ev)
	r.clock.Advance(notifier.CollectWindow)
	got := r.awaitMessages("chat", 1)[0]
	if want := notifier.Message(ev); got.Subject != want.Subject || got.Text != want.Text {
		t.Fatalf("message = %q / %q, want %q / %q", got.Subject, got.Text, want.Subject, want.Text)
	}
}

func TestAChannelSendsItsOwnImmediateEventsAtOnce(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", notifier.EventSucceeded))
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web"})
	if !r.d.Submit(notifier.Event{Type: notifier.EventSucceeded, Stack: "db", Run: "r2"}) {
		t.Fatal("immediate event not taken")
	}
	if got := r.awaitMessages("chat", 1); got[0].Event != notifier.EventSucceeded {
		t.Fatalf("first message = %+v", got[0])
	}
	r.clock.Advance(notifier.CollectWindow)
	if got := r.awaitMessages("chat", 2); got[1].Event != notifier.EventContainerFailed {
		t.Fatalf("collected message = %+v", got[1])
	}
}

func TestAWebhookSendsEveryEventAtOnce(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, notifier.Channel{Name: "hook", Type: notifier.TypeWebhook, Events: notifier.AllEvents},
		slack("chat"))
	types := []string{notifier.EventNotReady, notifier.EventReady, notifier.EventSucceeded}
	for _, typ := range types {
		ev := notifier.Event{Type: typ, Stack: "web"}
		if typ == notifier.EventSucceeded {
			ev.Run = "r1"
		}
		r.collect(ev)
	}
	got := r.awaitMessages("hook", 3)
	for i, typ := range types {
		if got[i].Event != typ || got[i].JSON == nil {
			t.Fatalf("webhook message %d = %+v", i, got[i])
		}
	}
	if n := len(r.send.messages("chat")); n != 0 {
		t.Fatalf("the collecting channel sent %d messages at once", n)
	}
	r.d.Close()
	if m := r.send.messages("chat"); len(m) != 1 || m[0].Subject != "Summary of 1 event" || !strings.Contains(m[0].Text, "Left out: 2 events") {
		t.Fatalf("chat got %+v", m)
	}
}

func TestARemovedChannelDropsWhatItCollected(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: "web"})
	r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: "db"})
	r.remove("chat")
	r.clock.Advance(notifier.CollectWindow)
	r.d.Close()
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("a removed channel sent %v", got)
	}
	if out := r.logs.String(); !strings.Contains(out, "the channel was removed") || !strings.Contains(out, "events=2") {
		t.Fatalf("log = %s", out)
	}
}

func TestCloseSendsTheOpenCollection(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"), slack("other"))
	for _, stack := range []string{"web", "db", "web"} {
		r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: stack})
	}
	r.d.Close()
	for _, name := range []string{"chat", "other"} {
		if got := r.send.messages(name); len(got) != 1 || got[0].Subject != "Summary of 3 events" {
			t.Fatalf("%s got %+v", name, got)
		}
	}
}

func TestALongDigestIsCutWithTheNumberLeftOut(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat"))
	const total = 400
	for i := range total {
		r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: fmt.Sprintf("a-stack-with-a-long-name-%03d", i)})
	}
	r.d.Close()
	got := r.send.messages("chat")
	if len(got) != 1 {
		t.Fatalf("%d messages", len(got))
	}
	m := got[0]
	if units := len(utf16.Encode([]rune(m.Subject + "\n" + m.Text))); units > kitnotify.MaxText {
		t.Fatalf("message has %d UTF-16 units", units)
	}
	shown := strings.Count(m.Text, "2026-03-01T")
	var more int
	last := m.Text[strings.LastIndex(m.Text, "\n")+1:]
	if _, err := fmt.Sscanf(last, "… and %d more", &more); err != nil || shown == 0 || shown+more != total {
		t.Fatalf("shown %d, last line %q (%v)", shown, last, err)
	}
	if m.Subject != "Summary of 400 events" {
		t.Fatalf("subject = %q", m.Subject)
	}
}

func TestDeliveredTellsWhetherAChannelReceivedTheEvent(t *testing.T) {
	for _, c := range []struct {
		name string
		send *chatSender
		want bool
	}{
		{"delivered", &chatSender{}, true},
		{"failed", &chatSender{fail: true}, false},
		{"cancelled at close", &chatSender{block: make(chan struct{})}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newCollectRig(t, c.send, slack("chat"), slack("chat2"))
			var calls atomic.Int32
			var got atomic.Bool
			r.collect(notifier.Event{Type: notifier.EventUpdateAvailable, Stack: "web", Delivered: func(ok bool) {
				calls.Add(1)
				got.Store(ok)
			}})
			r.d.Close()
			if calls.Load() != 1 || got.Load() != c.want {
				t.Fatalf("Delivered called %d times with %v, want once with %v", calls.Load(), got.Load(), c.want)
			}
		})
	}
}

// atomicString is a string that the test sets while the dispatcher reads it.
type atomicString struct{ v atomic.Value }

func (a *atomicString) Store(s string) { a.v.Store(s) }

func (a *atomicString) Load() string {
	s, _ := a.v.Load().(string)
	return s
}
