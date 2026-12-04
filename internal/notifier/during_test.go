package notifier_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func duringEvent(typ, stack string) notifier.Event {
	t := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	return notifier.Event{Type: typ, Stack: stack, Since: t, Time: t.Add(time.Minute),
		DuringStack: "proxy", DuringRun: "20260504T025900Z-00000001"}
}

func TestMessagesNameTheWorkOfAnotherStack(t *testing.T) {
	for _, typ := range []string{notifier.EventNotReady, notifier.EventReady, notifier.EventContainerFailed,
		notifier.EventRecovered, notifier.EventRecoveryFailed} {
		m := notifier.Message(duringEvent(typ, "app"))
		if !strings.Contains(m.Text, "during the run 20260504T025900Z-00000001 of stack proxy") {
			t.Errorf("%s text = %q", typ, m.Text)
		}
		var b map[string]any
		if err := json.Unmarshal(m.JSON, &b); err != nil || b["during_stack"] != "proxy" || b["during_run"] != "20260504T025900Z-00000001" {
			t.Errorf("%s json = %s", typ, m.JSON)
		}
	}
}

func TestAnActionWithoutARunIsNamedByItsLabel(t *testing.T) {
	ev := duringEvent(notifier.EventNotReady, "app")
	ev.DuringRun, ev.DuringAction = "", "container restart"
	m := notifier.Message(ev)
	if !strings.Contains(m.Text, "during the action container restart of stack proxy") || strings.Contains(m.Text, "because") {
		t.Fatalf("text = %q", m.Text)
	}
	var b map[string]any
	if err := json.Unmarshal(m.JSON, &b); err != nil || b["during_action"] != "container restart" || b["during_run"] != nil {
		t.Fatalf("json = %s", m.JSON)
	}
}

func TestAMessageWithoutOtherWorkHasNoDuringField(t *testing.T) {
	ev := duringEvent(notifier.EventNotReady, "app")
	ev.DuringStack, ev.DuringRun = "", ""
	m := notifier.Message(ev)
	if strings.Contains(m.Text, "during") || strings.Contains(string(m.JSON), "during") {
		t.Fatalf("message = %q / %s", m.Text, m.JSON)
	}
}

func TestADigestGroupsStacksUnderTheRun(t *testing.T) {
	var evs []notifier.Event
	for i := range 13 {
		evs = append(evs, duringEvent(notifier.EventNotReady, "app"+string(rune('a'+i))))
	}
	plain := duringEvent(notifier.EventContainerFailed, "solo")
	plain.DuringStack, plain.DuringRun = "", ""
	evs = append([]notifier.Event{plain}, evs...)
	text := notifier.DigestText(evs, time.Date(2026, 5, 4, 3, 1, 0, 0, time.UTC))
	const head = "During the run 20260504T025900Z-00000001 of stack proxy:"
	if strings.Count(text, head) != 1 || strings.Index(text, "Stack solo:") > strings.Index(text, head) {
		t.Fatalf("text = %q", text)
	}
	for _, s := range []string{"Stack appa:", "Stack appm:"} {
		if strings.Index(text, s) < strings.Index(text, head) {
			t.Fatalf("%s is not under the heading: %q", s, text)
		}
	}
}
