package tui

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The grants of control stations in Permissions of a station and on the stack detail. Stations, stacks, engines and
// fingerprints are made up.

// StationStacks answers from the grants and the action logs of the fake, one engine at a time; errs
// "stationstacks:<engine>" leaves an engine unasked. All grants are those of the first engine.
func (f *fakeBackend) StationStacks(_ context.Context, station string) (StationStacks, error) {
	f.count("stationstacks")
	engines := f.engines
	if len(engines) == 0 {
		engines = []string{control.EngineSystem}
	}
	var out StationStacks
	for i, engine := range engines {
		if err := f.fail("stationstacks", engine); err != nil {
			out.NotChecked = append(out.NotChecked, control.EngineNotChecked{Engine: engine, Reason: err.Error()})
			continue
		}
		f.mu.Lock()
		e := StationEngine{Engine: engine, Runs: StationRuns(f.deployLogs[engine], station)}
		for _, stack := range slices.Sorted(maps.Keys(f.grants)) {
			for _, g := range f.grants[stack] {
				if i == 0 && g.Station == station {
					e.Grants = append(e.Grants, g)
				}
			}
		}
		f.mu.Unlock()
		out.Engines = append(out.Engines, e)
	}
	return out, nil
}

// withStationStacks gives the fake two engines that answer and one that does not, grants of the station lab on
// three stacks and its orders in the log.
func withStationStacks(b *fakeBackend) {
	grant := func(id, action, stack, invalid string) []control.GrantInfo {
		return []control.GrantInfo{{Grant: control.Grant{ID: id, Station: "lab", Key: stationKeyLike, Action: action, Stack: stack}, Invalid: invalid}}
	}
	run := func(command, action, result, code string) control.DeployLogEntry {
		return control.DeployLogEntry{Time: at(29, 9, 0), Station: "lab", Command: command, Class: "change", Action: action, Stack: "shop", Result: result, ErrorCode: code}
	}
	b.engines = []string{control.EngineSystem, "rootless:demo", "rootless:away"}
	b.errs = map[string]error{"stationstacks:rootless:away": errors.New("not running")}
	b.grants = map[string][]control.GrantInfo{"a-shop": grant("g-00000001", control.GrantActionStackRestart, "shop", ""),
		"b-wiki": grant("g-00000002", control.GrantActionUpdateRun, "wiki", control.GrantKeyChanged),
		"c-gone": grant("g-00000003", control.GrantActionUpdateCheck, "gone", control.GrantStackMissing)}
	b.deployLogs = map[string][]control.DeployLogEntry{control.EngineSystem: {
		run(control.StackRestartCommand, control.GrantActionStackRestart, "success", ""),
		// A refused order is recorded under the command that brought it and is no run.
		run(control.StationStackOrderCommand, control.GrantActionUpdateRun, "failure", "order-not-permitted")}}
}

func stationGrantsModel(t *testing.T, lang i18n.Lang, width, rows int) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, lang, width, rows)
	withStationStacks(m.backend.(*fakeBackend))
	openPermissions(t, m, "lab", fakeGrants{})
	return m, f
}

// toStationRow moves to the row of the grants below the groups and Access.
func toStationRow(m *Model, id string) bool {
	return m.sys.stn.open.list.Select(kittui.ItemID(id))
}

func TestStationPermissionsListGrantsOfAllEnginesAndTheirRuns(t *testing.T) {
	m, _ := stationGrantsModel(t, i18n.English, wideWidth, 50)
	screen := flat(m.render())
	for _, want := range []string{"shop: restart the stack", "key changed", "stack gone", "all stacks of rootless:demo",
		"rootless:away was not asked: not running", "restart the stack: shop (system)"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the view lacks %q:\n%s", want, m.render())
		}
	}
	if strings.Contains(screen, "all stacks of system") || strings.Contains(screen, "update the stack: shop") {
		t.Errorf("all stacks of the system engine or a refused order is shown:\n%s", m.render())
	}
}

func TestStationGrantIsWithdrawnOnItsEngine(t *testing.T) {
	m, f := stationGrantsModel(t, i18n.English, wideWidth, 50)
	if !toStationRow(m, grantRowPrefix+"system:g-00000001") {
		t.Fatal("no row of the grant")
	}
	contains(t, m, "on the stack shop of system without an approval")
	send(m, "d")
	contains(t, m, "Withdraw the grant of the control station lab")
	f.report = `{"id":"g-00000001","removed":true}`
	send(m, "y")
	want := []string{"remove", "--confirm", "--output", "json", "--engine", "system", "--", "g-00000001"}
	if got := lastTail(t, f, len(want)); !slices.Equal(got, want) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStationAllStacksAreAllowedForRootlessOnlyWithATypedFingerprint(t *testing.T) {
	m, f := stationGrantsModel(t, i18n.English, wideWidth, 50)
	if !toStationRow(m, offerRowPrefix+"rootless:demo") {
		t.Fatal("no row to allow all stacks")
	}
	contains(t, m, "Only an admin with sudo")
	send(m, "enter")
	if m.set.form == nil || m.set.form.form.Values()["key"].Text != "" {
		t.Fatalf("the form is missing or prefilled:\n%s", m.render())
	}
	send(m, seq(typed("nonsense"), keys("ctrl+s"))...)
	contains(t, m, "as the control station shows it")
	for range "nonsense" {
		send(m, "backspace")
	}
	send(m, seq(typed(stationKeyLike), keys("ctrl+s"))...)
	contains(t, m, "Allow the control station lab every action", "of rootless:demo?")
	f.report = `{"id":"g-00000009","replaced":false}`
	send(m, "y")
	want := []string{"add", "--station", "lab", "--key", stationKeyLike, "--all-stacks", "--confirm", "--output", "json", "--engine", "rootless:demo"}
	if got := lastTail(t, f, len(want)); !slices.Equal(got, want) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStationPermissionsNarrowKeepSentenceAndGermanWords(t *testing.T) {
	m, _ := stationGrantsModel(t, i18n.German, 60, 40)
	toStationRow(m, offerRowPrefix+"rootless:demo")
	contains(t, m, "Admin mit", "sudo auf diesem Host")
	checkScreen(t, m.render(), 60, 40)
}

func TestStackDetailGrantsAControlStationWithItsFingerprint(t *testing.T) {
	b := detailGrantBackend()
	b.grants["demo-stack"] = append(b.grants["demo-stack"],
		control.GrantInfo{Grant: control.Grant{ID: "g-0a1b2c3f", Station: "lab", Key: stationKeyLike, Action: control.GrantActionStackRestart, Stack: "demo-stack"}, Invalid: control.GrantNotCoupled})
	m, f := sudoDetailModel(t, i18n.English, b, grantWidth, grantRows)
	m.hostStations = demoStations()
	send(m, toDetail...)
	tall(m)
	containsFlat(t, m, "control station lab", "invalid: not coupled", "ada")
	send(m, "z")
	if m.set.form == nil {
		t.Fatalf("no form:\n%s", m.render())
	}
	// Only a station with the role propose is offered.
	form := m.set.form.form
	if form.SetValue("user", kittui.FormValue{Choice: grantStationPrefix + "office"}) == nil {
		t.Fatal("a station of the role read is offered")
	}
	if err := form.SetValue("user", kittui.FormValue{Choice: grantStationPrefix + "lab"}); err != nil {
		t.Fatal(err)
	}
	if values := form.Values(); values["key"].Text != "" {
		t.Fatalf("the fingerprint is prefilled %q:\n%s", values["key"].Text, m.render())
	}
	send(m, "ctrl+s")
	containsFlat(t, m, "as the control station shows it")
	send(m, seq(keys("down", "down", "down"), typed(stationKeyLike), keys("ctrl+s"))...)
	containsFlat(t, m, "Allow the control station lab to restart the stack", "without an approval?", "For the key")
	f.report = reportGrantAd
	send(m, "y")
	want := []string{"--station", "lab", "--key", stationKeyLike, "--confirm", "--output", "json", "--", "stack.restart", "demo-stack"}
	if got := lastTail(t, f, len(want)); !slices.Equal(got, want) {
		t.Fatalf("arguments %q", got)
	}
	containsFlat(t, m, "The control station lab may now")
}

func TestStackDetailRefusesAFingerprintForAUser(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, detailGrantBackend(), grantWidth, grantRows)
	m.hostStations = demoStations()
	send(m, seq(toDetail, keys("z", "down", "down", "down"), typed(stationKeyLike), keys("ctrl+s"))...)
	containsFlat(t, m, "A fingerprint belongs to a control station only")
	if len(f.reqs) != 0 {
		t.Fatalf("something ran: %v", f.reqs)
	}
}

func TestGoldenSystemStationGrants(t *testing.T) {
	goldenSystem(t, "system.stations.grants", func(t *testing.T, m *Model) {
		withStationStacks(m.backend.(*fakeBackend))
		openPermissions(t, m, "lab", fakeGrants{})
		toStationRow(m, offerRowPrefix+"rootless:demo")
	})
}
