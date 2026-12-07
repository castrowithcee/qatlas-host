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

func TestADigestRowNamesTheWorkOfAnotherStack(t *testing.T) {
	plain := duringEvent(notifier.EventContainerFailed, "solo")
	plain.DuringStack, plain.DuringRun = "", ""
	text := notifier.DigestText([]notifier.Event{plain, duringEvent(notifier.EventNotReady, "app")}, time.Date(2026, 5, 4, 3, 1, 0, 0, time.UTC))
	if !strings.Contains(text, "\nstack app | not ready, during the run 20260504T025900Z-00000001 of stack proxy | 2026-05-04T03:01:00Z") ||
		strings.Count(text, "during") != 1 {
		t.Fatalf("text = %q", text)
	}
}
