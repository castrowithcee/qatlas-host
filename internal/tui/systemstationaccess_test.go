package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// accessModel is the stations page of a host with a rootless instance of a user who is no administrator (switched
// off), one of an administrator, which always answers, and the system engine.
func accessModel(t *testing.T, lang i18n.Lang, extra ...string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, lang, wideWidth, 40)
	m.snap.engines = append([]string{control.EngineSystem, "rootless:root-user"}, extra...)
	m.backend = accessBackend{m.backend.(*fakeBackend), map[string]control.StationAccessInfo{
		"rootless:alice": {}, "rootless:bob": {On: true}, "rootless:root-user": {On: true, Always: true}}}
	toStationsPage(t, m, demoStations())
	return m, f
}

func TestStationAccessIsShownOnlyWithAnInstanceThatHasASwitch(t *testing.T) {
	m, _ := accessModel(t, i18n.English)
	if strings.Contains(flat(m.render()), "stacks access") {
		t.Fatalf("a switch is shown without an instance that has one:\n%s", m.render())
	}
	m, _ = accessModel(t, i18n.English, "rootless:alice")
	send(m, "R")
	contains(t, m, "rootless:alice", "stacks access", "no administrator")
	if strings.Contains(flat(m.render()), "root-user") {
		t.Fatal("an instance of an administrator has a switch")
	}
}

func TestStationAccessSwitchesWithSudo(t *testing.T) {
	m, f := accessModel(t, i18n.English, "rootless:alice")
	f.report = `{"engine":"rootless:alice","answers_control_stations":true,"always":false}`
	send(m, "R", "s")
	contains(t, m, "Let the deploy service of rootless:alice answer", "$ sudo qhost control stacks-access on --engine")
	send(m, "n")
	if len(f.reqs) != 0 {
		t.Fatal("a cancelled switch asked for a command")
	}
	send(m, "s", "y")
	if got := strings.TrimPrefix(strings.Join(f.lastArgs(t), " "), "control "); got != "stacks-access on --engine rootless:alice --confirm --output json" {
		t.Fatalf("arguments %q", got)
	}
	contains(t, m, "The switch for rootless:alice is changed.")
}

func TestStationAccessAsksWhichOfSeveralInstances(t *testing.T) {
	m, f := accessModel(t, i18n.German, "rootless:alice", "rootless:bob")
	f.report = `{"engine":"rootless:alice","answers_control_stations":true,"always":false}`
	send(m, "R", "s")
	contains(t, m, "Instanz", "rootless:alice", "Stacks einer rootless Instanz")
	send(m, "ctrl+s")
	contains(t, m, "Soll der Deploy-Dienst von rootless:alice")
	send(m, "y")
	if got := strings.TrimPrefix(strings.Join(f.lastArgs(t), " "), "control "); got != "stacks-access on --engine rootless:alice --confirm --output json" {
		t.Fatalf("arguments %q", got)
	}
}
