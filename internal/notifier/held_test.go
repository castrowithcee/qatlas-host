package notifier

import (
	"strings"
	"testing"
)

func TestStacksHeldMessageNamesSourceNumberLimitsAndTheDecision(t *testing.T) {
	ev := Event{Type: EventStacksHeld, Held: &HeldNotice{Source: "/opt/stacks", Count: 12,
		Limits: []HeldLimit{{Name: "max-stacks", Max: 256}, {Name: "max-new", Max: 10}}}}
	m := Message(ev)
	if m.Subject != "12 new stacks held back" {
		t.Errorf("subject %q", m.Subject)
	}
	for _, want := range []string{"/opt/stacks", "256 stacks in total (max-stacks)", "10 new stacks at once (max-new)", "open Qatlas Host"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q: %s", want, m.Text)
		}
	}
	if !strings.Contains(string(m.JSON), `"held":{"source":"/opt/stacks","count":12`) {
		t.Errorf("JSON = %s", m.JSON)
	}
	if got := subjectOf(ev).String(); !strings.Contains(got, "/opt/stacks") {
		t.Errorf("subject of the digest %q", got)
	}
	ev.Instance = "example-alice"
	if got := Message(ev).Text; !strings.Contains(got, "/opt/stacks (rootless engine of example-alice)") {
		t.Errorf("text of a rootless engine %q", got)
	}
}
