package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

const (
	svcListUnits = "demo-idle.service loaded inactive dead Demo idle service\n" +
		"ssh.service loaded active running OpenBSD Secure Shell server\n" +
		"demo-web.service loaded active running Demo web server\n" +
		"demo-batch.service loaded failed failed Demo nightly batch job\n" +
		"qhost-hook.service loaded active running Webhook receiver of qhost\n"
	svcListFiles = "demo-idle.service disabled enabled\n" +
		"ssh.service enabled enabled\n" +
		"demo-web.service enabled enabled\n" +
		"demo-batch.service static -\n" +
		"qhost-hook.service enabled enabled\n"
	svcShow = "Type=simple\nDescription=Demo web server\nLoadState=loaded\nActiveState=active\nSubState=running\n" +
		"UnitFileState=enabled\nStateChangeTimestamp=@1700000000\n"
	svcNoAccess = "Hint: You are currently not seeing messages from other users and the system.\n"
	svcLogAsked = "host service --output json --lines 20 -- demo-web.service"
)

// fakeServices answers systemctl and journalctl the way a host does. journal is the answer of journalctl,
// noAccess makes it the hint of a caller outside the journal groups.
type fakeServices struct {
	noAccess bool
	journal  string
	calls    [][]string
}

func (f *fakeServices) exec(_ context.Context, argv []string) ([]byte, []byte, error) {
	f.calls = append(f.calls, argv)
	switch {
	case argv[0] == "journalctl" && f.noAccess:
		return nil, []byte(svcNoAccess), nil
	case argv[0] == "journalctl":
		return []byte(f.journal), nil, nil
	case argv[1] == "list-units":
		return []byte(svcListUnits), nil, nil
	case argv[1] == "list-unit-files":
		return []byte(svcListFiles), nil, nil
	}
	return []byte(svcShow), nil, nil
}

// toServicesPage opens the services page of the System area; the list is read from f.
func toServicesPage(t *testing.T, m *Model, f *fakeServices) {
	t.Helper()
	m.sys.svc.reader = hostservices.Reader{Exec: f.exec}
	m.setZone(kittui.ZoneSubtabs)
	send(m, "left", "left", "down") // the first page wraps round to the last, profiles; services come before
	if m.sys.page != pageServices || !m.sys.svc.read {
		t.Fatalf("page %s, read %v: %v", m.sys.page, m.sys.svc.read, m.sys.svc.err)
	}
}

func selectService(t *testing.T, m *Model, unit string) {
	t.Helper()
	if !m.sys.svc.list.Select(kittui.ItemID(unit)) {
		t.Fatalf("no row for %s", unit)
	}
}

func TestServicesListFailedFirstInPlainWords(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{})
	screen := m.render()
	var order []string
	for _, line := range strings.Split(screen, "\n") {
		for _, unit := range []string{"demo-batch", "demo-web", "qhost-hook", "ssh.service", "demo-idle"} {
			if strings.Contains(line, unit) {
				order = append(order, unit)
			}
		}
	}
	if want := []string{"demo-batch", "demo-web", "qhost-hook", "ssh.service", "demo-idle"}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v:\n%s", order, want, screen)
	}
	flatScreen := flat(screen)
	for _, want := range []string{"failed", "running", "stopped", "when needed", "managed by Qatlas Host, Webhook receiver of qhost"} {
		if !strings.Contains(flatScreen, want) {
			t.Errorf("no %q:\n%s", want, screen)
		}
	}
}

func TestServicesOfQhostOfferNoAction(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{})
	selectService(t, m, "qhost-hook.service")
	if screen := flat(m.render()); !strings.Contains(screen, "which manages it itself") || strings.Contains(screen, "boot off") {
		t.Fatalf("no note, or an action is offered:\n%s", screen)
	}
	send(m, "S", "ctrl+r")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("an action of qhost's own service asked or ran: %v", f.reqs)
	}
}

func TestServicesOnlyOfferTheActionsThatApply(t *testing.T) {
	for unit, want := range map[string][]kittui.ActionID{
		"demo-web.service":   {actServiceStop, actServiceRestart, actServiceDisable},
		"demo-idle.service":  {actServiceStart, actServiceRestart, actServiceEnable},
		"demo-batch.service": {actServiceStart, actServiceRestart},
	} {
		m, _ := systemModel(t, i18n.English, wideWidth, 40)
		toServicesPage(t, m, &fakeServices{})
		selectService(t, m, unit)
		var got []kittui.ActionID
		for _, h := range m.serviceHints() {
			got = append(got, h.Action)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s offers %v, want %v", unit, got, want)
		}
	}
}

func TestServiceStopAsksWithTheCommandAndRunsHostApply(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{})
	selectService(t, m, "demo-web.service")
	send(m, "S")
	screen := flat(m.render())
	if !strings.Contains(screen, "Stop demo-web.service now?") || !strings.Contains(screen, "$ systemctl stop -- demo-web.service") {
		t.Fatalf("the question lacks the sentence or the command:\n%s", screen)
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "apply", "--confirm", "--output", "json", "--", "service.stop", "demo-web.service"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v", f.execs)
	}
}

func TestServiceKeysAskTheirOwnQuestion(t *testing.T) {
	for key, want := range map[string]string{"ctrl+r": "Restart demo-web.service?", "D": "Stop starting demo-web.service at boot?"} {
		m, _ := systemModel(t, i18n.English, wideWidth, 40)
		toServicesPage(t, m, &fakeServices{})
		selectService(t, m, "demo-web.service")
		send(m, key)
		if screen := flat(m.render()); !strings.Contains(screen, want) {
			t.Errorf("%s: no %q:\n%s", key, want, screen)
		}
	}
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{})
	selectService(t, m, "demo-idle.service")
	send(m, "s")
	if screen := flat(m.render()); !strings.Contains(screen, "Start demo-idle.service now?") {
		t.Errorf("no start question:\n%s", screen)
	}
}

func TestServiceThatDoesNotApplySaysSo(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{})
	selectService(t, m, "demo-web.service")
	send(m, "s")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(toldNotice(m), "does not apply to demo-web.service") {
		t.Fatalf("notice %q, modal %v", toldNotice(m), m.modal)
	}
}

func TestSshAndDockerQuestionsNameTheConsequenceInTheLanguage(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "Stopping SSH can end your own connection",
		i18n.German: "Stoppen von SSH kann deine eigene Verbindung trennen"} {
		m, _ := systemModel(t, lang, wideWidth, 40)
		toServicesPage(t, m, &fakeServices{})
		selectService(t, m, "ssh.service")
		send(m, "S")
		if screen := flat(m.render()); !strings.Contains(screen, want) {
			t.Errorf("%v: no %q:\n%s", lang, want, screen)
		}
	}
}

func TestServiceViewShowsFactsAndTheLastLogLines(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{journal: "2026-01-02T10:00:00+0000 host demo[1]: started\n2026-01-02T10:00:05+0000 host demo[1]: ready\n"})
	selectService(t, m, "demo-web.service")
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"Description: Demo web server", "Since:", "Starts at boot: yes", "started", "ready"} {
		if !strings.Contains(screen, want) {
			t.Errorf("no %q:\n%s", want, screen)
		}
	}
	send(m, "esc")
	if m.sys.svc.open != nil {
		t.Fatal("esc did not close the service")
	}
}

func TestServiceLogWithoutAccessIsReadThroughSudoAfterAQuestion(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.reports = func([]string) string {
		return `{"unit":"demo-web.service","log_available":true,"log":["line from sudo one","line from sudo two"]}`
	}
	toServicesPage(t, m, &fakeServices{noAccess: true})
	selectService(t, m, "demo-web.service")
	send(m, "enter")
	screen := flat(m.render())
	if !strings.Contains(screen, "Only root may read the log of demo-web.service") || !strings.Contains(screen, "sudo qhost "+svcLogAsked) {
		t.Fatalf("no question with the command:\n%s", screen)
	}
	send(m, "y")
	if len(f.execs) != 1 || !strings.HasSuffix(strings.Join(f.execs[0].Args, " "), svcLogAsked) {
		t.Fatalf("commands %v", f.execs)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "line from sudo two") {
		t.Fatalf("the log read through sudo is not shown:\n%s", screen)
	}
}

func TestServiceLogNotReadSaysSoInsteadOfShowingNothing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toServicesPage(t, m, &fakeServices{noAccess: true})
	selectService(t, m, "demo-web.service")
	send(m, "enter", "n")
	if screen := flat(m.render()); !strings.Contains(screen, "The log of the service was not read.") || len(f.reqs) != 0 {
		t.Fatalf("a refused log read is silent:\n%s", screen)
	}
}

func TestGoldenSystemServices(t *testing.T) {
	goldenSystem(t, "system.services", func(t *testing.T, m *Model) { toServicesPage(t, m, &fakeServices{}) })
}

func TestGoldenSystemServicesOwn(t *testing.T) {
	goldenSystem(t, "system.services.own", func(t *testing.T, m *Model) {
		toServicesPage(t, m, &fakeServices{})
		selectService(t, m, "qhost-hook.service")
	})
}

func TestGoldenSystemServiceView(t *testing.T) {
	goldenSystem(t, "system.service.view", func(t *testing.T, m *Model) {
		toServicesPage(t, m, &fakeServices{journal: "2026-01-02T10:00:00+0000 host demo[1]: started\n2026-01-02T10:00:05+0000 host demo[1]: ready\n"})
		selectService(t, m, "demo-web.service")
		send(m, "enter")
	})
}

func TestGoldenSystemServiceQuestion(t *testing.T) {
	goldenSystem(t, "system.service.stop.ssh", func(t *testing.T, m *Model) {
		toServicesPage(t, m, &fakeServices{})
		selectService(t, m, "ssh.service")
		send(m, "S")
	})
}

func TestGoldenSystemServiceLogAsk(t *testing.T) {
	goldenSystem(t, "system.service.logask", func(t *testing.T, m *Model) {
		toServicesPage(t, m, &fakeServices{noAccess: true})
		selectService(t, m, "demo-web.service")
		send(m, "enter")
	})
}
