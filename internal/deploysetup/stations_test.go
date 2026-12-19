package deploysetup

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const (
	stationAccounts = "qhost-control:x:991:991::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\n" +
		"qhost-control-propose:x:992:992::/var/lib/qhost-control-propose:/usr/local/bin/qhost-control-shell\n"
	stationGroups = "qhost-control:x:991:\nqhost-control-propose:x:992:\n"
)

// withStations adds the accounts of the control stations to the host.
func (f *fakeHost) withStations() {
	f.appendTo("/etc/passwd", stationAccounts)
	f.appendTo("/etc/group", stationGroups)
}

func TestSetupMakesTheChannelsForControlStationsAndRepeatsWithoutChange(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	f.withStations()
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	want := "d /run/qhost-stations 0755 root root -\n" +
		"d /run/qhost-stations/read 0755 root root -\n" +
		"d /run/qhost-stations/read/system 2750 root qhost-control -\n" +
		"d /run/qhost-stations/propose 0755 root root -\n" +
		"d /run/qhost-stations/propose/system 2750 root qhost-control-propose -\n"
	if got := f.read(StationsTmpfilesConf); got != want {
		t.Fatalf("rule\n%s\nwant\n%s", got, want)
	}
	made, start := slices.Index(f.calls, "systemd-tmpfiles --create "+StationsTmpfilesConf), slices.Index(f.calls, "systemctl enable --now qhost-deploy")
	if made < 0 || made > start {
		t.Fatalf("the channels come after the start: %q", f.calls)
	}
	if got := planCommands(t, f); len(got) != 0 {
		t.Fatalf("a repeat plans %v", got)
	}
	if list, err := Instances(f.root); err != nil || len(list) != 0 {
		t.Fatalf("the rule counts as the instances %v, %v", list, err)
	}
}

func TestInstanceSetupMakesItsChannelsForControlStations(t *testing.T) {
	h := newInstanceHost(t)
	h.withStations()
	if _, err := h.setUpInstance("alice"); err != nil {
		t.Fatal(err)
	}
	got := h.read(StationsTmpfilesConf)
	for _, want := range []string{"d /run/qhost-stations/read/rootless-alice 2750 alice qhost-control -\n",
		"d /run/qhost-stations/propose/rootless-alice 2750 alice qhost-control-propose -\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("rule lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "/system ") {
		t.Errorf("a host without the system service has its channel:\n%s", got)
	}
	if p, err := h.host.PlanInstance(context.Background(), "alice"); err != nil || !p.Empty() {
		t.Fatalf("a repeat plans %v, %v", p.Commands(), err)
	}
}

func TestWithoutAnAccountOfTheControlStationsTheSetupMakesNoChannel(t *testing.T) {
	f := setUpHost(t)
	if f.host.exists(StationsTmpfilesConf) {
		t.Fatal("the rule exists")
	}
	if ok, err := f.host.StationChannelsCurrent(); err != nil || !ok {
		t.Fatalf("current = %v, %v", ok, err)
	}
	// With one account only its role gets a channel.
	f.appendTo("/etc/passwd", strings.SplitAfter(stationAccounts, "\n")[0])
	f.appendTo("/etc/group", strings.SplitAfter(stationGroups, "\n")[0])
	rule, _, err := f.host.StationFolders()
	if err != nil || !strings.Contains(string(rule), "/read/system") || strings.Contains(string(rule), control.StationRolePropose) {
		t.Fatalf("rule %q, %v", rule, err)
	}
}

func TestTheRefreshGivesServicesOfAnEarlierReleaseTheirChannelsAndCanBeTakenBack(t *testing.T) {
	h := newInstanceHost(t)
	h.withStations()
	inst, _ := NewInstance("alice")
	h.put(UnitPath(), "earlier unit\n")
	h.put(TemplatePath(), "earlier template\n")
	h.put(inst.TmpfilesConf(), "d "+inst.ChannelDir()+"\n")
	if ok, err := h.host.StationChannelsCurrent(); err != nil || ok {
		t.Fatalf("current before = %v, %v", ok, err)
	}
	var undo []func(context.Context) error
	if err := h.host.RefreshStationChannels(context.Background(), func(fn func(context.Context) error) { undo = append(undo, fn) }); err != nil {
		t.Fatal(err)
	}
	if h.read(UnitPath()) != string(packaging.DeployUnit) || h.read(TemplatePath()) != string(packaging.DeployInstanceUnit) {
		t.Fatal("a unit of the earlier release stays")
	}
	if want := []string{"systemctl daemon-reload", "systemd-tmpfiles --create " + StationsTmpfilesConf}; !slices.Equal(h.calls, want) {
		t.Fatalf("ran %v, want %v", h.calls, want)
	}
	if ok, err := h.host.StationChannelsCurrent(); err != nil || !ok {
		t.Fatalf("current after = %v, %v", ok, err)
	}
	for _, p := range []string{"/run/qhost-stations/read/system", "/run/qhost-stations/propose/rootless-alice"} {
		if !h.host.exists(p) {
			t.Errorf("%s is missing", p)
		}
	}
	for _, fn := range slices.Backward(undo) {
		if err := fn(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if h.host.exists(StationsDir) {
		t.Fatal("the folders stay after the way back")
	}
}

func TestPlanRestartsARunningServiceOnlyForItsOwnMissingChannel(t *testing.T) {
	f := setUpHost(t)
	f.withStations()
	if got := planCommands(t, f); !slices.Contains(got, "systemctl try-restart qhost-deploy") {
		t.Fatalf("plan %v", got)
	}
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(f.host.path(StationsDir + "/propose")); err != nil {
		t.Fatal(err)
	}
	want := []string{"systemd-tmpfiles --create " + StationsTmpfilesConf, "systemctl try-restart qhost-deploy"}
	if got := planCommands(t, f); !slices.Equal(got, want) {
		t.Fatalf("plan %v, want %v", got, want)
	}
}
