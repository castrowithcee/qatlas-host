package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// stationKeyLike is the form of a fingerprint of invented letters, made at run time.
var stationKeyLike = "SHA256:" + strings.Repeat("k", 43)

// fakeGrants gives every group of this program the state of on, else off.
type fakeGrants struct{ on map[string]string }

func (f fakeGrants) Groups(station string) ([]stationgate.Held, error) {
	var out []stationgate.Held
	for _, g := range stationperms.Groups() {
		h := stationgate.Held{Permission: stationperms.Permission{Station: station, Group: g}, State: stationgate.StateOff}
		if state, ok := f.on[g]; ok {
			h.State, h.Expires = state, "2027-01-31"
		}
		out = append(out, h)
	}
	return out, nil
}

// stationRunLog answers the action log with entries of the host changes.
type stationRunLog struct{ entries []control.HostLogEntry }

func (l stationRunLog) LogList(context.Context, control.HostLogListArgs) (control.HostLogListResult, error) {
	return control.HostLogListResult{Entries: l.entries}, nil
}

func (stationRunLog) LogVerify(context.Context) (control.HostLogVerifyResult, error) {
	return control.HostLogVerifyResult{}, nil
}

func demoRuns() stationRunLog {
	entry := func(day int, station, result, code, action string) control.HostLogEntry {
		return control.HostLogEntry{Time: at(day, 8, 15), Action: auditlog.OperationHostChange, Result: result, ErrorCode: code,
			Station: station, Change: &control.HostLogChange{ActionID: action}}
	}
	return stationRunLog{[]control.HostLogEntry{
		entry(27, "lab", auditlog.ResultSuccess, "", "service.restart"),
		entry(26, "lab", auditlog.ResultFailure, "change-unclear", "service.restart"),
		// Approved by an administrator: recorded for him, without a station.
		entry(25, "", auditlog.ResultSuccess, "", "updates.apply"),
		entry(24, "office", auditlog.ResultSuccess, "", "user.create"),
	}}
}

// permissionsModel is the view of the station, which is opened over grants and the demo runs.
func permissionsModel(t *testing.T, lang i18n.Lang, station string, grants fakeGrants) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, lang, wideWidth, 40)
	openPermissions(t, m, station, grants)
	return m, f
}

func openPermissions(t *testing.T, m *Model, station string, grants fakeGrants) {
	t.Helper()
	m.loc = time.UTC
	m.stationGrants, m.hostLog = grants, demoRuns()
	toStationsPage(t, m, demoStations())
	if station == "lab" {
		send(m, "down")
	}
	send(m, "enter")
	if m.sys.stn.open == nil || m.sys.stn.open.id != station {
		t.Fatalf("the permissions of %s are not open:\n%s", station, m.render())
	}
}

func TestEveryPermissionGroupHasItsSentenceInBothLanguages(t *testing.T) {
	en, de := stationPermsEnglish(), stationPermsGerman()
	for _, g := range stationperms.Groups() {
		id := permGroupText(g)
		if en[id] == "" || de[id] == "" || en[id] == de[id] {
			t.Errorf("the group %s lacks its sentence in both languages", g)
		}
	}
}

func TestStationPermissionsShowEveryGroupAccessAndTheDirectRunsOnly(t *testing.T) {
	m, _ := permissionsModel(t, i18n.English, "lab", fakeGrants{})
	screen := flat(m.render())
	for _, g := range stationperms.Groups() {
		contains(t, m, g)
	}
	contains(t, m, "Access", "Run without an approval", "service.restart", "unclear", "done")
	for _, gone := range []string{"updates.apply", "user.create", "SHA256:ZyXwVu"} {
		if strings.Contains(screen, gone) {
			t.Errorf("the view shows %q:\n%s", gone, screen)
		}
	}
	send(m, "end")
	contains(t, m, "Access cannot be allowed")
	send(m, "enter")
	if m.set.form != nil {
		t.Fatal("Access opened a form")
	}
}

func TestStationPermissionIsTurnedOnOnlyWithATypedFingerprint(t *testing.T) {
	m, f := permissionsModel(t, i18n.English, "lab", fakeGrants{})
	send(m, "enter")
	if m.set.form == nil || m.set.form.form.Values()["key"].Text != "" {
		t.Fatalf("the form is missing or prefilled:\n%s", m.render())
	}
	if strings.Contains(m.render(), "SHA256:ZyXwVu") {
		t.Fatal("the form offers the key this host holds")
	}
	send(m, seq(typed("nonsense"), keys("ctrl+s"))...)
	contains(t, m, "as the control station shows it")
	for range "nonsense" {
		send(m, "backspace")
	}
	send(m, seq(typed(stationKeyLike), keys("down"), typed("2027-02-01"), keys("ctrl+s"))...)
	contains(t, m, "without an approval?", "station-permission-add lab")
	send(m, "y")
	want := []string{hostchange.ActionPermissionAdd, "lab", stationperms.Groups()[0], stationKeyLike, "2027-02-01"}
	if got := lastTail(t, f, len(want)); !slices.Equal(got, want) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStationPermissionIsTurnedOffAfterAQuestion(t *testing.T) {
	group := stationperms.Groups()[0]
	m, f := permissionsModel(t, i18n.English, "lab", fakeGrants{map[string]string{group: stationgate.StateValid}})
	contains(t, m, "2027-01-31", "turn off")
	send(m, "enter")
	if m.set.form != nil {
		t.Fatal("a permission that is on opened the form")
	}
	send(m, "d")
	contains(t, m, "Turn off the group "+group)
	send(m, "y")
	if got, want := lastTail(t, f, 3), []string{hostchange.ActionPermissionRemove, "lab", group}; !slices.Equal(got, want) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStationPermissionsOfTheRoleReadSayWhyNothingTurnsOn(t *testing.T) {
	m, f := permissionsModel(t, i18n.English, "office", fakeGrants{})
	m.hostLog = stationRunLog{}
	send(m, "R")
	contains(t, m, "has the role read", "Nothing yet.")
	send(m, "enter")
	if m.set.form != nil || len(f.reqs) != 0 {
		t.Fatal("a station of the role read got a form")
	}
	send(m, "esc")
	if m.sys.stn.open != nil {
		t.Fatal("esc keeps the view open")
	}
}

func TestStationInviteWithOwnServerNamesEveryGroupAndTheConsequence(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = inviteReport(demoPairToken(t, testNow.Add(time.Hour)))
	toStationsPage(t, m, demoStations())
	// The role, then the choice of the approval.
	send(m, seq(keys("n"), typed("camp"), keys("down", "pick:next", "down", "pick:next", "ctrl+s"))...)
	screen := flat(m.render())
	want := "--own-server=" + strings.Join(stationperms.Groups(), ",")
	for _, w := range []string{want, "Whoever takes over this control station", "Restart services, except", "Install updates as root", "software from a fixed list"} {
		if !strings.Contains(screen, w) {
			t.Fatalf("the question lacks %q:\n%s", w, screen)
		}
	}
	send(m, "y")
	if !strings.Contains(strings.Join(f.lastArgs(t), " "), want) {
		t.Fatalf("arguments %q", f.lastArgs(t))
	}
}

func TestStationInviteNeverPreselectsOwnServerAndDropsItOnARoleChange(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, demoStations())
	approve := func() string { return string(m.set.form.form.Values()["approve"].Choice) }
	send(m, "n")
	if approve() != approveEvery {
		t.Fatalf("the form starts with %q", approve())
	}
	send(m, seq(keys("down", "pick:next", "down", "pick:next"))...)
	if approve() != approveOwn {
		t.Fatalf("Own server was not chosen: %q", approve())
	}
	send(m, "up", "pick:prev")
	send(m, "pick:next")
	if approve() != approveEvery {
		t.Fatal("Own server stays after the role changed")
	}
	// Chosen with the role read it is refused, not dropped silently.
	send(m, "pick:prev", "down", "pick:next", "ctrl+s")
	contains(t, m, "Own server needs the role propose.")
	send(m, "up", "pick:next", "ctrl+s")
	contains(t, m, "Invite a control station")
	if strings.Contains(flat(m.render()), "--own-server") || len(f.reqs) != 0 {
		t.Fatalf("an invitation without Own server named it:\n%s", m.render())
	}
}

func TestGoldenSystemStationPermissions(t *testing.T) {
	goldenSystem(t, "system.stations.perms", func(t *testing.T, m *Model) { openPermissions(t, m, "lab", fakeGrants{}) })
}

func TestGoldenSystemStationPermissionForm(t *testing.T) {
	goldenSystem(t, "system.stations.perm.form", func(t *testing.T, m *Model) {
		openPermissions(t, m, "lab", fakeGrants{})
		send(m, "enter")
	})
}

func TestGoldenSystemStationOwnServer(t *testing.T) {
	goldenSystem(t, "system.stations.ownserver", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, seq(keys("n"), typed("camp"), keys("down", "pick:next", "down", "pick:next", "ctrl+s"))...)
	})
}
