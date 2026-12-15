package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

type fakeStations struct {
	list  control.StationListResult
	err   error
	reads int
}

func (f *fakeStations) StationList(context.Context) (control.StationListResult, error) {
	f.reads++
	return f.list, f.err
}

// demoStations are two invented stations, one that was never seen.
func demoStations() *fakeStations {
	seen := at(28, 9, 30)
	return &fakeStations{list: control.StationListResult{Stations: []control.StationInfo{
		{ID: "office", Role: control.StationRoleRead, Fingerprint: "SHA256:AbCdEf0123456789AbCdEf0123456789AbCdEf01234", LastAccess: &seen},
		{ID: "lab", Role: control.StationRolePropose, Fingerprint: "SHA256:ZyXwVu9876543210ZyXwVu9876543210ZyXwVu98765"},
	}}}
}

func toStationsPage(t *testing.T, m *Model, h HostStations) {
	t.Helper()
	m.hostStations = h
	m.setZone(kittui.ZoneSubtabs)
	send(m, "left", "left") // the first tab wraps round to the last, the services, and one more to the stations
	if m.sys.page != pageStations {
		t.Fatalf("page %s, want the control stations page", m.sys.page)
	}
	send(m, "down")
}

func TestGoldenSystemStations(t *testing.T) {
	goldenSystem(t, "system.stations", func(t *testing.T, m *Model) { toStationsPage(t, m, demoStations()) })
}

func TestGoldenSystemStationsEmpty(t *testing.T) {
	goldenSystem(t, "system.stations.empty", func(t *testing.T, m *Model) { toStationsPage(t, m, &fakeStations{}) })
}

func TestStationsListIdRoleFingerprintAndLastAccess(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.loc = time.UTC
	toStationsPage(t, m, demoStations())
	screen := flat(m.render())
	for _, want := range []string{"office", "lab", "read", "propose", "SHA256:AbCdEf", "2026-10-28 09:30:00", "never"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, screen)
		}
	}
}

func TestStationsEmptyNamesTheKeyFile(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, &fakeStations{})
	if screen := flat(m.render()); !strings.Contains(screen, control.StationKeysFile) {
		t.Fatalf("the empty page does not name the key file:\n%s", screen)
	}
}

func TestStationsShowNoControlCharacters(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, &fakeStations{list: control.StationListResult{Stations: []control.StationInfo{
		{ID: "evil\x1b[2J", Role: "re\x07ad", Fingerprint: "fp\x1b]0;x\x07"}}}})
	if screen := m.render(); strings.Contains(screen, "\x07") || strings.Contains(screen, "\x1b[2J") || strings.Contains(screen, "\x1b]") {
		t.Fatalf("a control character reached the screen:\n%q", screen)
	}
}

func TestStationRemoveAsksAndRunsTheRootAction(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	h := demoStations()
	toStationsPage(t, m, h)
	send(m, "d")
	screen := flat(m.render())
	if !strings.Contains(screen, "Remove control station office?") || !strings.Contains(screen, control.StationKeysFile) {
		t.Fatalf("the question:\n%s", screen)
	}
	send(m, "n")
	if len(f.reqs) != 0 {
		t.Fatal("a cancelled remove asked for a command")
	}
	send(m, "d", "y")
	if got := lastTail(t, f, 2); !slices.Equal(got, []string{hostchange.ActionControlRemove, "office"}) {
		t.Fatalf("arguments %q", got)
	}
	if h.reads < 2 {
		t.Fatalf("the list was not read again after the change: %d reads", h.reads)
	}
}

func TestStationsExplainAHostServiceThatCannotBeReached(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, &fakeStations{err: control.ErrNotAdmin()})
	if screen := flat(m.render()); !strings.Contains(screen, "reserved for administrators") {
		t.Fatalf("the page:\n%s", screen)
	}
	m, _ = systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, nil)
	m.hostStations = nil
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "does not reach the host service") {
		t.Fatalf("the page:\n%s", screen)
	}
}
