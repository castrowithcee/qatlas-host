package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// blockedPortBackend is the demo with a first stack that publishes two ports the firewall blocks.
func blockedPortBackend(ports ...int) *fakeBackend {
	b := settingsBackend()
	b.stacks.Stacks[0].BlockedPorts = ports
	return b
}

func TestBlockedPortIsShownInTheDetailWithTheButton(t *testing.T) {
	m := newSettingsModel(t, blockedPortBackend(8080, 9000))
	send(m, "enter")
	contains(t, m, "The firewall blocks ports of the stack.", "Port 8080/tcp", "Port 9000/tcp", "does not let it through", "P opens one", "open port")
}

func TestNoBlockedPortShowsNoHintAndNoButton(t *testing.T) {
	m := newSettingsModel(t, blockedPortBackend())
	send(m, "enter")
	if s := m.render(); contains2(s, "Ports the firewall blocks") || contains2(s, "open port") {
		t.Fatalf("hint or button without a blocked port:\n%s", s)
	}
	send(m, "P")
	if m.set.form != nil {
		t.Fatal("a form opened without a blocked port")
	}
}

func TestBlockedPortFormAsksFirewallOpenWithPortAndReason(t *testing.T) {
	m := newSettingsModel(t, blockedPortBackend(8080, 9000))
	send(m, "enter", "P")
	contains(t, m, "Open a blocked port", "8080/tcp", "Reason")
	send(m, seq(keys("tab"), typed("demo blog"), keys("ctrl+s"))...)
	s := flat(m.render())
	for _, w := range []string{"Open port 8080 (tcp) in the firewall for everyone?", "ufw allow 8080/tcp comment 'demo blog'"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("question lacks %q:\n%s", w, s)
		}
	}
}

func TestBlockedPortFormRefusesAMissingReasonAtTheField(t *testing.T) {
	m := newSettingsModel(t, blockedPortBackend(8080))
	send(m, "enter", "P", "ctrl+s")
	if m.modal != nil {
		t.Fatal("a missing reason reached the question")
	}
	contains(t, m, "a reason is required")
}

func TestBlockedPortIsAWarningOfTheOverview(t *testing.T) {
	var s snapshot
	s.stacks = control.StacksResult{Stacks: []control.StackInfo{{Name: "demo", BlockedPorts: []int{8080}}, {Name: "calm"}}}
	rows := buildRows(s)
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	hints := m.deployHints(rows)
	if len(hints) != 1 || hints[0].stack.name != "demo" || !strings.Contains(hints[0].word, "port 8080 blocked") {
		t.Fatalf("hints: %+v", hints)
	}
	s.stacks.Stacks[0].BlockedPorts = []int{8080, 9000, 9001}
	hints = m.deployHints(buildRows(s))
	if len(hints) != 1 || !strings.Contains(hints[0].word, "port 8080 (+2) blocked") {
		t.Fatalf("hints: %+v", hints)
	}
	de := overviewModel(t, i18n.German, wideWidth, overviewRows)
	if hints := de.deployHints(buildRows(s)); len(hints) != 1 || !strings.Contains(hints[0].word, "Port 8080 (+2) gesperrt") {
		t.Fatalf("german hints: %+v", hints)
	}
}
