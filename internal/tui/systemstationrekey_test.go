package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const rekeyReportOpen = `[{"name":"web.example.org","station":"office","result":"swapped","reason":"","next_step":""},` +
	`{"name":"db.example.org:2222","station":"office","result":"open","reason":"no-connection","next_step":"x"},` +
	`{"name":"old.example.org","station":"office","result":"open","reason":"refused (not-rekeyable)","next_step":"x"}]`

func TestStationRekeyAsksThenRunsTheCommandAndShowsTheOpenHosts(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = rekeyReportOpen
	toStationsPage(t, m, demoStations())
	send(m, "u")
	screen := flat(m.render())
	for _, want := range []string{"Replace the key of this host as a control station on every coupled host?", "$ sudo qhost control rekey --confirm --output json", "does not help"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "n")
	if len(f.reqs) != 0 {
		t.Fatal("a cancelled replacement asked for a command")
	}
	send(m, "u", "y")
	if got := strings.Join(f.lastArgs(t), " "); got != "rekey --confirm --output json" && got != "control rekey --confirm --output json" {
		t.Fatalf("arguments %q", got)
	}
	screen = flat(m.render())
	for _, want := range []string{"The new key is on 1 of 3 coupled hosts.", "db.example.org:2222 (station office): No connection to the host.", "old.example.org (station office): The host refused the swap.", "An administrator of that host removes the station"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the result lacks %q:\n%s", want, screen)
		}
	}
}

func TestStationRekeyShowsNoOpenHostWhenAllSwapped(t *testing.T) {
	m, f := systemModel(t, i18n.German, wideWidth, 40)
	f.report = `[{"name":"web.example.org","station":"office","result":"swapped","reason":"","next_step":""}]`
	toStationsPage(t, m, demoStations())
	send(m, "u", "y")
	screen := flat(m.render())
	if !strings.Contains(screen, "Der neue Schlüssel ist auf 1 von 1 gekoppelten Hosts.") || strings.Contains(screen, "nehmen noch nur") {
		t.Fatalf("the result:\n%s", screen)
	}
}

func TestStationRekeyShowsTheReasonAndNextStepOfAFailure(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.runErr = exitCode(t, "1")
	f.stderr = "qhost: not-running: the host service does not run\nStart it with 'sudo systemctl start qhost'.\n"
	toStationsPage(t, m, demoStations())
	send(m, "u", "y")
	screen := flat(m.render())
	for _, want := range []string{"The key was not replaced", "the host service does not run", "Start it with"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the failure lacks %q:\n%s", want, screen)
		}
	}
}

func TestControlMarksAnOpenKeySwapInListAndView(t *testing.T) {
	h := openSwapHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 44)
	screen := flat(m.render())
	for _, want := range []string{"Key swap", "open", "Key swap open: a host still accepts only an older key"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the list lacks %q:\n%s", want, screen)
		}
	}
	send(m, "enter")
	screen = flat(m.render())
	if !strings.Contains(screen, "It is moved at its next contact while the purpose") {
		t.Fatalf("the view lacks the note:\n%s", screen)
	}
}

func TestGoldenControlListKeySwap(t *testing.T) {
	goldenControl(t, "control.list.keyswap", goldenRows+6, openSwapHosts)
}

func TestGoldenControlHostKeySwap(t *testing.T) {
	goldenControl(t, "control.host.keyswap", 44, openSwapHosts, "enter")
}

func TestGoldenSystemStationRekeyAsk(t *testing.T) {
	goldenSystem(t, "system.stations.rekeyask", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, "u")
	})
}

func TestGoldenSystemStationRekeyed(t *testing.T) {
	goldenSystem(t, "system.stations.rekeyed", func(t *testing.T, m *Model) {
		m.root = (&fakeRoot{report: rekeyReportOpen}).hook()
		toStationsPage(t, m, demoStations())
		send(m, "u", "y")
	})
}

func openSwapHosts() *fakeHosts {
	h := demoHosts()
	h.res.Hosts[0].KeySwapOpen = true
	return h
}
