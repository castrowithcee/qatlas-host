package notifier_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestEveryMessageOfAnEventFromARootlessEngineNamesTheEngine(t *testing.T) {
	const label = "web (rootless engine of example-alice)"
	for _, typ := range notifier.AllEvents {
		// Stacks held back belong to a source, not to a stack; see held_test.go.
		if typ == notifier.EventStacksHeld {
			continue
		}
		ev := duringEvent(typ, "web")
		ev.Instance = "example-alice"
		m := notifier.Message(ev)
		if !strings.Contains(m.Subject+m.Text, label) {
			t.Errorf("%s: subject %q, text %q", typ, m.Subject, m.Text)
		}
		var b map[string]any
		if err := json.Unmarshal(m.JSON, &b); err != nil || b["instance"] != "example-alice" || b["stack"] != "web" {
			t.Errorf("%s: json = %s, %v", typ, m.JSON, err)
		}
		ev.Instance = ""
		if m := notifier.Message(ev); strings.Contains(m.Subject+m.Text+string(m.JSON), "rootless") || strings.Contains(string(m.JSON), "instance") {
			t.Errorf("%s: an event without an engine names one: %+v", typ, m)
		}
	}
}

func TestADigestKeepsStacksOfTheSameNameFromDifferentEnginesApart(t *testing.T) {
	user := duringEvent(notifier.EventContainerFailed, "web")
	user.Instance = "example-alice"
	system := duringEvent(notifier.EventContainerFailed, "web")
	text := notifier.DigestText([]notifier.Event{user, system, user}, time.Date(2026, 5, 4, 3, 1, 0, 0, time.UTC))
	if strings.Count(text, "\ncontainer of stack web (rootless engine of example-alice) |") != 2 || strings.Count(text, "\ncontainer of stack web |") != 1 {
		t.Fatalf("text = %q", text)
	}
}
