package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestUpdatesInstallAllAsksWithPackagesAndRunsHostApplyLive(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "I")
	screen := flat(m.render())
	for _, want := range []string{"Install all available updates, as listed below?", "libdemo1", "demo-tools", "cannot be undone", "waits up to 10 minutes"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "demo-server  3.1-2") {
		t.Errorf("a held package is offered:\n%s", screen)
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "apply", "--confirm", "--output", "json", "--", "packages.upgrade"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) || !f.reqs[0].Live {
		t.Fatalf("commands %v, requests %v", f.execs, f.reqs)
	}
}

func TestUpdatesSecurityNamesOnlyTheSecurityUpdates(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "s")
	if screen := flat(m.render()); !strings.Contains(screen, "Install the security updates listed below?") {
		t.Fatalf("no security question:\n%s", screen)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "apply", "--confirm", "--output", "json", "--", "packages.upgrade-security", "libdemo1"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v", f.execs)
	}
}

func TestUpdatesRefreshAsksAndTheOutputReachesTheTerminal(t *testing.T) {
	m, f := systemModel(t, i18n.German, wideWidth, 40)
	f.stderr = "Hit:1 demo\n"
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "l")
	if screen := flat(m.render()); !strings.Contains(screen, "Die Liste der verfügbaren Pakete auffrischen?") {
		t.Fatalf("no refresh question:\n%s", screen)
	}
	send(m, "y")
	if len(f.execs) != 1 || f.execs[0].Args[len(f.execs[0].Args)-1] != "packages.refresh" || f.live.String() != f.stderr {
		t.Fatalf("commands %v, terminal %q", f.execs, f.live.String())
	}
}

func TestUpdatesWithNothingToInstallSaySo(t *testing.T) {
	ov := demoUpdates()
	ov.Updates = ov.Updates[2:] // only the held one
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, ov, nil)
	send(m, "I")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(toldNotice(m), "nothing to install") {
		t.Fatalf("notice %q, modal %v", toldNotice(m), m.modal)
	}
}

func TestGoldenSystemUpdatesAskInstallAll(t *testing.T) {
	goldenSystem(t, "system.updates.ask.all", func(t *testing.T, m *Model) { toUpdatesPage(t, m, demoUpdates(), nil); send(m, "I") })
}

func TestGoldenSystemUpdatesAskSecurity(t *testing.T) {
	goldenSystem(t, "system.updates.ask.security", func(t *testing.T, m *Model) { toUpdatesPage(t, m, demoUpdates(), nil); send(m, "s") })
}

func TestGoldenSystemUpdatesAskRefresh(t *testing.T) {
	goldenSystem(t, "system.updates.ask.refresh", func(t *testing.T, m *Model) { toUpdatesPage(t, m, demoUpdates(), nil); send(m, "l") })
}

func TestUpdatesQuestionDoesNotBoundTheWaitOnDnf(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	ov := demoUpdates()
	ov.Backend = "dnf"
	toUpdatesPage(t, m, ov, nil)
	send(m, "I")
	screen := flat(m.render())
	if strings.Contains(screen, "up to 10 minutes") || !strings.Contains(screen, "however long that takes") {
		t.Errorf("the wait on dnf is bounded:\n%s", screen)
	}
}
