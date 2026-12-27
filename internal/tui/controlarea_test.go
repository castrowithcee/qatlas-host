package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

type fakeHosts struct {
	res     control.HostsResult
	err     error
	reads   int
	refresh []bool
	// props is what the proposals of the host answer; listErr and sendErr make the list and a proposal or withdrawal fail.
	props []control.StationProposal
	// stackProps and listed shape the part of the list for stacks.
	stackProps []control.StationStackProposal
	listed     control.ControlProposalsResult
	listErr    error
	sendErr    error
	lists      int
	proposed   []control.ControlProposeArgs
	withdrawn  []control.ControlWithdrawArgs
	moves      fakeMoves
	profiles   fakeProfiles
}

func (f *fakeHosts) ControlHosts(_ context.Context, refresh bool) (control.HostsResult, error) {
	f.reads++
	f.refresh = append(f.refresh, refresh)
	return f.res, f.err
}

func (f *fakeHosts) ControlProposals(_ context.Context, _ string) (control.ControlProposalsResult, error) {
	f.lists++
	res := f.listed
	res.Proposals, res.StackProposals = f.props, f.stackProps
	return res, f.listErr
}

func (f *fakeHosts) ControlPropose(_ context.Context, a control.ControlProposeArgs) (control.StationProposal, error) {
	if f.sendErr != nil {
		return control.StationProposal{}, f.sendErr
	}
	f.proposed = append(f.proposed, a)
	return control.StationProposal{ID: "p-1", State: control.ProposalOpen}, nil
}

func (f *fakeHosts) ControlWithdraw(_ context.Context, a control.ControlWithdrawArgs) (control.StationProposal, error) {
	if f.sendErr != nil {
		return control.StationProposal{}, f.sendErr
	}
	f.withdrawn = append(f.withdrawn, a)
	return control.StationProposal{ID: a.ID, State: control.ProposalWithdrawn}, nil
}

// demoHosts are three invented hosts: one that answered, one whose key changed and one not asked yet.
func demoHosts() *fakeHosts {
	checked := at(28, 9, 30)
	cpu := 12.0
	entry := func(name string, port int) control.HostEntry {
		return control.HostEntry{Name: name, Address: strings.TrimSuffix(name, ":2222"), Port: port, KeyType: "ssh-ed25519",
			Fingerprint: "SHA256:AbCdEf0123456789AbCdEf0123456789AbCdEf01234", StationID: "office", Role: "read", PairedAt: at(20, 8, 0)}
	}
	up, bad, fresh := entry("web.example.org", 22), entry("db.example.org:2222", 2222), entry("new.example.org", 22)
	up.State, up.CheckedAt = control.HostReachable, &checked
	up.Version = control.HostReading[string]{Available: true, Value: "v1.4.0"}
	up.Usage = control.HostReading[control.HostUsageResult]{Available: true, Value: usage.Usage{CPUPercent: &cpu, Cores: 4,
		Load:        &usage.Load{One: 0.5, Five: 0.4, Fifteen: 0.3},
		Memory:      &usage.Memory{TotalBytes: 8 << 30, UsedBytes: 2 << 30, AvailableBytes: 6 << 30},
		Swap:        &usage.Memory{TotalBytes: 2 << 30, UsedBytes: 0, AvailableBytes: 2 << 30},
		Filesystems: []usage.Filesystem{{Mount: "/", Device: "/dev/sda1", Type: "ext4", TotalBytes: 100 << 30, UsedBytes: 40 << 30, FreeBytes: 60 << 30}}}}
	up.Alerts = control.HostReading[[]control.StationAlert]{Available: true, Value: []control.StationAlert{
		{Time: at(27, 22, 15), Program: "demo", Service: "demo-app.service"}, {Time: at(28, 3, 40), Program: "worker"}}}
	listed := at(28, 6, 0)
	up.LastBackup = control.HostReading[control.StationBackupResult]{Available: true, Value: control.StationBackupResult{Enabled: true,
		Last: &control.StationBackupLast{Finished: at(28, 3, 5), Result: control.StationBackupOK}}}
	up.OpenUpdates = control.HostReading[control.HostUpdatesResult]{Available: true, Value: control.HostUpdatesResult{Supported: true,
		Open: 7, Security: 2, RebootRequired: true, ListUpdated: &listed}}
	bad.State, bad.Reason, bad.CheckedAt = control.HostUnreachable, "host-key", &checked
	fresh.State = control.HostNotChecked
	return &fakeHosts{res: control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{up, bad, fresh}}}
}

// controlModel is a model with the area on, opened on it and the hosts read.
func controlModel(t *testing.T, lang i18n.Lang, h *fakeHosts, width, rows int) *Model {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.hosts, m.ctl.on = h, true
	send(m, "go:control")
	return m
}

func TestControlAreaAppearsOnlyWithTheAreaOn(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	if slices.Contains(areaIDs(m), areaControl) {
		t.Fatal("the area is shown while the purpose area is off")
	}
	m.ctl.areaSrc = func() bool { return true }
	m.readChoice()
	got := areaIDs(m)
	i := slices.Index(got, areaControl)
	if i < 0 || got[i-1] != areaDeployment || got[i+1] != areaPlatform {
		t.Fatalf("areas %v: Control belongs between Deployment and Settings", got)
	}
	contains(t, m, "Control")
	m.ctl.areaSrc = func() bool { return false }
	m.readChoice()
	if slices.Contains(areaIDs(m), areaControl) {
		t.Fatal("the area stays shown after the purpose area was switched off")
	}
}

func TestControlAreaLeavesWhenTheHostServiceSaysItIsOff(t *testing.T) {
	h := demoHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	h.res.AreaOn = false
	send(m, "R")
	if m.area == areaControl || slices.Contains(areaIDs(m), areaControl) {
		t.Fatalf("area %s, the area is still shown", m.area)
	}
}

func TestControlListShowsTheThreeStates(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), 200, 20)
	m.loc = time.UTC
	screen := flat(m.render())
	for _, want := range []string{"web.example.org", "reachable", "v1.4.0", "12 %", "25 %", "40 %", "db.example.org:2222",
		"unreachable: host key changed", "new.example.org", "not checked yet", "not available", "2026-10-28 09:30:00", "never", "every 5 minutes", "2026-10-28 ok", "7 (2 security), restart"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list lacks %q:\n%s", want, m.render())
		}
	}
}

func TestControlListInGerman(t *testing.T) {
	m := controlModel(t, i18n.German, demoHosts(), 190, 20)
	contains(t, m, "Leitstelle", "erreichbar", "nicht erreichbar: Host-Key geändert", "noch nicht abgefragt", "nicht verfügbar", "alle 5 Minuten")
}

func TestControlListReadsOnEntryAndRefreshesOnReload(t *testing.T) {
	h := demoHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	send(m, "R")
	if !slices.Equal(h.refresh, []bool{false, true}) {
		t.Fatalf("reads %v, want the plain read on entry and the refresh on reload", h.refresh)
	}
}

func TestControlRefreshDoesNotBlock(t *testing.T) {
	h := demoHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	cmd := m.reloadAll()
	if cmd == nil {
		t.Fatal("the refresh did not start")
	}
	contains(t, m, "Asking the hosts now", "web.example.org")
	if again := m.ctl.Read(true); again != nil {
		t.Fatal("a second refresh started while one is under way")
	}
	drain(m, cmd)
	if strings.Contains(m.render(), "Asking the hosts now") {
		t.Fatal("the note stays after the answer")
	}
}

func TestControlEmptyListSaysHowToPair(t *testing.T) {
	h := &fakeHosts{res: control.HostsResult{AreaOn: true}}
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	contains(t, m, "No host is coupled", "Host > Control stations")
	m = controlModel(t, i18n.German, h, wideWidth, 20)
	contains(t, m, "kein Host gekoppelt", "Host > Leitstellen")
}

func TestControlHostServiceNotReachable(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{client.ErrNotRunning, "host service is not running"},
		{errors.New("boom"), "The hosts cannot be read: boom"},
	}
	for _, c := range cases {
		m := controlModel(t, i18n.English, &fakeHosts{err: c.err}, wideWidth, 20)
		contains(t, m, c.want)
	}
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 20)
	m.ctl.on = true
	send(m, "go:control")
	contains(t, m, "does not reach the host service")
}

func TestControlFailedReadKeepsTheListRead(t *testing.T) {
	h := demoHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	h.err = errors.New("boom")
	send(m, "R")
	contains(t, m, "web.example.org", "The last read failed")
}

func TestControlHostViewShowsEveryField(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), wideWidth, 50)
	m.loc = time.UTC
	send(m, "enter")
	screen := flat(m.render())
	for _, want := range []string{"web.example.org", "State", "reachable", "Cores", "0.50 / 0.40 / 0.30", "2.0 GiB / 8.0 GiB 25 %", "Swap",
		"File systems", "40.0 GiB / 100.0 GiB 40 %", "Address", "Port", "ssh-ed25519", "SHA256:AbCdEf0123456789AbCdEf0123456789AbCdEf01234",
		"ID of this station on the host", "office", "Paired since", "2026-10-20 08:00:00",
		"Alerts: out of memory", "2026-10-27 22:15:00", "demo (demo-app.service)", "2026-10-28 03:40:00", "worker",
		"2026-10-28 03:05:00 ok", "7 (2 security), restart", "Restart needed", "Package list updated", "2026-10-28 06:00:00"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the view lacks %q:\n%s", want, m.render())
		}
	}
	send(m, "esc")
	if m.ctl.Open() {
		t.Fatal("esc did not close the view")
	}
}

func TestControlHostViewNamesCauseAndNextStep(t *testing.T) {
	cases := map[string]string{
		"host-key":       "Nothing was sent",
		"rejected":       "removed the access of this control station",
		"no-connection":  "firewall",
		"invalid-answer": "another version of Qatlas Host",
		"timeout":        "did not answer in time",
		"strange":        "does not know: strange",
	}
	for reason, want := range cases {
		h := demoHosts()
		h.res.Hosts[1].Reason = reason
		m := controlModel(t, i18n.English, h, wideWidth, 50)
		send(m, "down", "enter")
		contains(t, m, "Next step", want)
	}
	m := controlModel(t, i18n.German, demoHosts(), wideWidth, 50)
	send(m, "down", "enter")
	contains(t, m, "Nächster Schritt", "nichts gesendet", "Kennung dieser Leitstelle auf dem Host")
	m = controlModel(t, i18n.German, demoHosts(), wideWidth, 50)
	send(m, "enter")
	contains(t, m, "Alarme: Speicher voll")
}

func TestControlHostWithoutTheAlertsQuestionShowsNotAvailable(t *testing.T) {
	h := demoHosts()
	h.res.Hosts[0].Alerts = control.HostReading[[]control.StationAlert]{}
	m := controlModel(t, i18n.English, h, wideWidth, 50)
	m.loc = time.UTC
	send(m, "enter")
	screen := flat(m.render())
	if strings.Contains(screen, "out of memory") || !strings.Contains(screen, "Alerts") || !strings.Contains(screen, "not available") {
		t.Fatalf("the view:\n%s", m.render())
	}
}

func TestControlHostViewDrawsForeignTextAsText(t *testing.T) {
	h := demoHosts()
	h.res.Hosts[0].Name = "web\x1b[31m.example.org"
	h.res.Hosts[0].Version.Value = "v1\x1b]0;x\a"
	m := controlModel(t, i18n.English, h, wideWidth, 50)
	send(m, "enter")
	if screen := m.render(); strings.ContainsAny(screen, "\x1b\a") && strings.Contains(screen, "\x1b[31m.example") {
		t.Fatalf("a control sequence of the host reached the screen:\n%q", screen)
	}
}

func TestControlHostViewScrollsAndKeepsAfterRefresh(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), narrowWidth, 12)
	send(m, "enter")
	first, scrolls := m.render(), barShown(m)
	send(m, "pgdown")
	if !scrolls || m.render() == first {
		t.Fatal("the view did not scroll")
	}
	send(m, "R")
	if !m.ctl.Open() {
		t.Fatal("a reload closed the view")
	}
}

func TestControlHostViewOfAHostThatWentSaysSo(t *testing.T) {
	h := demoHosts()
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	send(m, "enter")
	h.res.Hosts = nil
	send(m, "R")
	contains(t, m, "The host is not there any more.")
}

func TestControlHelpPageExists(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), wideWidth, 30)
	if got := m.helpScreens(); !slices.Contains(got, "control") {
		t.Fatalf("help screens %v", got)
	}
}
