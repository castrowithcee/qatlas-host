package notifier_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func monitorNotReady(stack string, since time.Time) notifier.Event {
	return notifier.Event{Type: notifier.EventNotReady, Stack: stack, Since: since}
}

func monitorReady(stack string, since time.Time, after time.Duration) notifier.Event {
	return notifier.Event{Type: notifier.EventReady, Stack: stack, Since: since, Time: since.Add(after)}
}

// digestOf collects the events on one channel and returns the single message it sends.
func digestOf(t *testing.T, events ...notifier.Event) kitnotify.Message {
	t.Helper()
	r := newCollectRig(t, &chatSender{}, slack("chat", 60))
	for _, ev := range events {
		r.collect(ev)
	}
	r.d.Close()
	got := r.send.messages("chat")
	if len(got) != 1 {
		t.Fatalf("%d messages, want one", len(got))
	}
	return got[0]
}

func TestAShortOutageOfEveryStackIsOneEntry(t *testing.T) {
	var events []notifier.Event
	for i := range 13 {
		stack := fmt.Sprintf("app%02d", i+1)
		events = append(events, monitorNotReady(stack, digestStart))
	}
	for i := range 13 {
		events = append(events, monitorReady(fmt.Sprintf("app%02d", i+1), digestStart, 30*time.Second))
	}
	events = append(events, notifier.Event{Type: notifier.EventSucceeded, Stack: "app01", Run: "r1"})
	m := digestOf(t, events...)
	if m.Subject != "14 events for 13 stacks" {
		t.Fatalf("subject = %q", m.Subject)
	}
	want := "Stack app01:\n- briefly not ready from 2026-03-01T10:00:00Z, ready again after 30s\n- succeeded: 2026-03-01T10:00:00Z\n\nStack app02:\n"
	if !strings.HasPrefix(m.Text, want) || strings.Count(m.Text, "briefly not ready") != 13 || strings.Contains(m.Text, "not-ready") {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestAnOpenOutageStaysAsItsOwnEvent(t *testing.T) {
	m := digestOf(t,
		monitorNotReady("web", digestStart), monitorReady("web", digestStart, 30*time.Second),
		monitorNotReady("db", digestStart), monitorNotReady("web", digestStart.Add(time.Minute)))
	if m.Subject != "3 events for 2 stacks" {
		t.Fatalf("subject = %q", m.Subject)
	}
	want := "Stack web:\n- briefly not ready from 2026-03-01T10:00:00Z, ready again after 30s\n- not-ready: 2026-03-01T10:00:00Z\n\nStack db:\n- not-ready: 2026-03-01T10:00:00Z"
	if m.Text != want {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestRepeatedOutagesOfOneStackAreOneEntryWithCountAndTotal(t *testing.T) {
	later := digestStart.Add(2 * time.Minute)
	m := digestOf(t,
		monitorNotReady("web", digestStart), monitorReady("web", digestStart, 30*time.Second),
		monitorNotReady("web", later), monitorReady("web", later, 45*time.Second),
		notifier.Event{Type: notifier.EventSucceeded, Stack: "web", Run: "r1"})
	if m.Subject != "2 events for stack web" {
		t.Fatalf("subject = %q", m.Subject)
	}
	want := "Stack web:\n- briefly not ready 2 times from 2026-03-01T10:00:00Z, ready again after 1m15s in total\n- succeeded: 2026-03-01T10:00:00Z"
	if m.Text != want {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestANotReadyOfARunIsNeverPaired(t *testing.T) {
	m := digestOf(t,
		notifier.Event{Type: notifier.EventNotReady, Stack: "web", Run: "r1", Since: digestStart},
		monitorReady("web", digestStart, 30*time.Second))
	if m.Subject != "2 events for stack web" || strings.Contains(m.Text, "briefly") {
		t.Fatalf("subject = %q, text = %q", m.Subject, m.Text)
	}
	if !strings.Contains(m.Text, "- not-ready: ") || !strings.Contains(m.Text, "- ready: ") {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestAReadyWithoutANotReadyStaysAsItIs(t *testing.T) {
	m := digestOf(t, monitorReady("web", digestStart, 30*time.Second), monitorNotReady("web", digestStart.Add(time.Minute)))
	if m.Subject != "2 events for stack web" || strings.Contains(m.Text, "briefly") {
		t.Fatalf("subject = %q, text = %q", m.Subject, m.Text)
	}
}

func TestAPairAloneIsOneEvent(t *testing.T) {
	m := digestOf(t, monitorNotReady("web", digestStart), monitorReady("web", digestStart, 30*time.Second))
	if m.Subject != "1 event for stack web" {
		t.Fatalf("subject = %q", m.Subject)
	}
	if m.Text != "Stack web:\n- briefly not ready from 2026-03-01T10:00:00Z, ready again after 30s" {
		t.Fatalf("text = %q", m.Text)
	}
}

func TestPairedOutagesCountAsOneWhenTheDigestIsCut(t *testing.T) {
	var events []notifier.Event
	const stacks = 300
	for i := range stacks {
		name := fmt.Sprintf("a-stack-with-a-long-name-%03d", i)
		events = append(events, monitorNotReady(name, digestStart), monitorReady(name, digestStart, 30*time.Second))
	}
	m := digestOf(t, events...)
	if m.Subject != "300 events for 300 stacks" {
		t.Fatalf("subject = %q", m.Subject)
	}
	var more int
	last := m.Text[strings.LastIndex(m.Text, "\n")+1:]
	shown := strings.Count(m.Text, "briefly not ready")
	if _, err := fmt.Sscanf(last, "… and %d more", &more); err != nil || shown == 0 || shown+more != stacks {
		t.Fatalf("shown %d, last line %q (%v)", shown, last, err)
	}
}

func TestANotReadyWithoutATimeIsNotPaired(t *testing.T) {
	m := digestOf(t, notifier.Event{Type: notifier.EventNotReady, Stack: "web"}, notifier.Event{Type: notifier.EventReady, Stack: "web"})
	if m.Subject != "2 events for stack web" || strings.Contains(m.Text, "0001-01-01") || strings.Contains(m.Text, "briefly") {
		t.Fatalf("subject = %q, text = %q", m.Subject, m.Text)
	}
}
