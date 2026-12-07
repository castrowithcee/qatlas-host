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
	r := &collectRig{t: t, clock: &stepClock{now: digestStart}, send: s, list: list, logs: &lockedBuffer{}}
	store := creds{}
	for _, c := range list {
		store[notifier.SecretName(c.Name)] = "https://hooks.example.test/" + c.Name
		store[notifier.KeyName(c.Name)] = demoKey
	}
	cfg := notifier.DispatchConfig{Sender: s, Channels: r.channels, Creds: store, Clock: r.clock,
		Log: slog.New(slog.NewTextHandler(r.logs, nil)), Grace: 50 * time.Millisecond}
	notifier.SetIdle(&cfg, func(n int) { r.seen.Store(int64(n)) })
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

// collect submits an event a channel collects and waits until the digest goroutine waits with it, so the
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

func slack(name string, wait int, immediate ...string) notifier.Channel {
	return notifier.Channel{Name: name, Type: notifier.TypeSlack, Events: notifier.AllEvents, DigestWait: wait, ImmediateEvents: immediate}
}

func TestABurstOfEventsIsSentAsOneMessageAfterTheQuietTime(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 60))
	for i := range 27 {
		if i > 0 {
			r.clock.Advance(time.Second)
		}
		stack := fmt.Sprintf("app%02d", i%13+1)
		typ := notifier.EventNotReady
		switch {
		case i == 26:
			typ = notifier.EventSucceeded
		case i >= 13:
			typ = notifier.EventReady
		}
		r.collect(notifier.Event{Type: typ, Stack: stack, Run: "r1"})
	}
	r.clock.Advance(59 * time.Second)
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("sent before the quiet time ended: %v", got)
	}
	r.clock.Advance(time.Second)
	m := r.awaitMessages("chat", 1)[0]
	r.d.Close()
	if got := r.send.messages("chat"); len(got) != 1 {
		t.Fatalf("%d messages, want one", len(got))
	}
	if m.Subject != "27 events for 13 stacks" || m.JSON != nil {
		t.Fatalf("subject = %q, json = %s", m.Subject, m.JSON)
	}
	want := "Stack app01:\n- not-ready: 2026-03-01T10:00:00Z\n- ready: 2026-03-01T10:00:13Z\n- succeeded: 2026-03-01T10:00:26Z\n\nStack app02:\n"
	if !strings.HasPrefix(m.Text, want) || strings.Count(m.Text, "2026-03-01T") != 27 {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestEventsThatKeepComingAreSentAfterFiveMinutes(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 60))
	for i := range 10 {
		if i > 0 {
			r.clock.Advance(30 * time.Second)
		}
		r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	}
	r.clock.Advance(30 * time.Second)
	m := r.awaitMessages("chat", 1)[0]
	if m.Subject != "10 events for stack web" || strings.Count(m.Text, "2026-03-01T") != 10 {
		t.Fatalf("message = %q / %q", m.Subject, m.Text)
	}
	r.collect(notifier.Event{Type: notifier.EventRecovered, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(time.Minute)
	if got := r.awaitMessages("chat", 2); got[1].Subject != "Stack web: Container web-app-1 recovered" {
		t.Fatalf("second message = %q", got[1].Subject)
	}
}

func TestASingleCollectedEventIsSentAsItsOwnMessage(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 30))
	ev := notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r9", Commit: "0123456789abcdef", Error: "boom"}
	r.collect(ev)
	r.clock.Advance(30 * time.Second)
	got := r.awaitMessages("chat", 1)[0]
	if want := notifier.Message(ev); got.Subject != want.Subject || got.Text != want.Text {
		t.Fatalf("message = %q / %q, want %q / %q", got.Subject, got.Text, want.Subject, want.Text)
	}
}

func TestAnImmediateEventGoesAtOnceAndLeavesTheCollectionRunning(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 60, notifier.EventRollbackFailed))
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web"})
	r.clock.Advance(30 * time.Second)
	r.collect(notifier.Event{Type: notifier.EventSucceeded, Stack: "web"})
	r.clock.Advance(20 * time.Second)
	if !r.d.Submit(notifier.Event{Type: notifier.EventRollbackFailed, Stack: "db", Run: "r2"}) {
		t.Fatal("immediate event not taken")
	}
	if got := r.awaitMessages("chat", 1); got[0].Event != notifier.EventRollbackFailed {
		t.Fatalf("first message = %+v", got[0])
	}
	// The quiet time counts from the last collected event, not from the immediate one.
	r.clock.Advance(40 * time.Second)
	got := r.awaitMessages("chat", 2)
	if got[1].Subject != "2 events for stack web" {
		t.Fatalf("digest = %q / %q", got[1].Subject, got[1].Text)
	}
}

func TestAWebhookSendsEveryEventAtOnce(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, notifier.Channel{Name: "hook", Type: notifier.TypeWebhook, Events: notifier.AllEvents},
		slack("chat", 60))
	for _, typ := range []string{notifier.EventNotReady, notifier.EventReady, notifier.EventSucceeded} {
		r.collect(notifier.Event{Type: typ, Stack: "web", Run: "r1"})
	}
	got := r.awaitMessages("hook", 3)
	for i, typ := range []string{notifier.EventNotReady, notifier.EventReady, notifier.EventSucceeded} {
		if got[i].Event != typ || got[i].JSON == nil {
			t.Fatalf("webhook message %d = %+v", i, got[i])
		}
	}
	if n := len(r.send.messages("chat")); n != 0 {
		t.Fatalf("the collecting channel sent %d messages at once", n)
	}
}

func TestARemovedChannelDropsWhatItCollected(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 60))
	r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: "web"})
	r.collect(notifier.Event{Type: notifier.EventReady, Stack: "web"})
	r.remove("chat")
	r.clock.Advance(time.Minute)
	r.d.Close()
	if got := r.send.messages("chat"); len(got) != 0 {
		t.Fatalf("a removed channel sent %v", got)
	}
	if out := r.logs.String(); !strings.Contains(out, "the channel was removed") || !strings.Contains(out, "events=2") {
		t.Fatalf("log = %s", out)
	}
}

func TestCloseSendsTheOpenDigests(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 600), slack("other", 60))
	for _, stack := range []string{"web", "db", "web"} {
		r.collect(notifier.Event{Type: notifier.EventNotReady, Stack: stack})
	}
	r.d.Close()
	for _, name := range []string{"chat", "other"} {
		if got := r.send.messages(name); len(got) != 1 || got[0].Subject != "3 events for 2 stacks" {
			t.Fatalf("%s got %+v", name, got)
		}
	}
}

func TestALongDigestIsCutWithTheNumberLeftOut(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", 60))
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
	if m.Subject != "400 events for 400 stacks" {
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
			r := newCollectRig(t, c.send, slack("chat", 60), slack("chat2", 60))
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
