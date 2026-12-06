package deploysetup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEventsFoldersOfASystemHostAndItsInstances(t *testing.T) {
	h := newInstanceHost(t)
	h.put(UnitPath(), "unit")
	for _, u := range []string{"carol", "alice", "ghost"} {
		inst, _ := NewInstance(u)
		h.put(inst.TmpfilesConf(), "d "+inst.ChannelDir()+"\n")
	}
	rule, dirs, err := h.host.EventsFolders()
	if err != nil {
		t.Fatal(err)
	}
	want := "d /var/spool/qhost-events 0751 root qhost -\n" +
		"d /var/spool/qhost-events/system 2770 root qhost -\n" +
		"d /var/spool/qhost-events/alice 2770 alice qhost -\n" +
		"d /var/spool/qhost-events/carol 2770 carol qhost -\n"
	if string(rule) != want {
		t.Fatalf("rule:\n%s\nwant\n%s", rule, want)
	}
	if len(dirs) != 4 || dirs[0] != EventsDir {
		t.Fatalf("dirs %v", dirs)
	}
}

func TestSetupWritesTheRuleOfTheDropFolders(t *testing.T) {
	f := newFakeHost(t, baseGroups, basePasswd)
	if _, err := f.setUp(); err != nil {
		t.Fatal(err)
	}
	want := "d /var/spool/qhost-events 0751 root qhost -\nd /var/spool/qhost-events/system 2770 root qhost -\n"
	if got := f.read(EventsTmpfilesConf); got != want {
		t.Fatalf("events rule: %q, want %q", got, want)
	}
}

func TestEventsFoldersWithoutAnyServiceHoldOnlyTheRoot(t *testing.T) {
	h := newInstanceHost(t)
	rule, _, err := h.host.EventsFolders()
	if err != nil || string(rule) != "d /var/spool/qhost-events 0751 root qhost -\n" {
		t.Fatalf("rule %q, err %v", rule, err)
	}
}

// A host set up by an earlier release has no drop folders: the plan makes them and restarts the host service, which
// lists the root folder as an optional writable path, and the deploy service, which lists its own.
func TestPlanMakesTheDropFoldersOfAnOlderSetup(t *testing.T) {
	f := setUpHost(t)
	if err := os.RemoveAll(f.host.path(EventsDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.host.path(EventsTmpfilesConf)); err != nil {
		t.Fatal(err)
	}
	f.hostActive = true
	got := planCommands(t, f)
	want := []string{
		"write " + EventsTmpfilesConf + " (mode 0644): d /var/spool/qhost-events 0751 root qhost -; d /var/spool/qhost-events/system 2770 root qhost -",
		"systemd-tmpfiles --create " + EventsTmpfilesConf,
		"systemctl try-restart qhost.service",
		"systemctl try-restart qhost-deploy",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("plan\n%v\nwant\n%v", got, want)
	}
}

func TestPlanOfASetUpHostWithItsDropFoldersIsEmpty(t *testing.T) {
	f := setUpHost(t)
	f.hostActive = true
	if got := planCommands(t, f); len(got) != 0 {
		t.Fatalf("plan %v", got)
	}
}

func TestRefreshEventsMakesTheFoldersOfTheInstancesWithoutRestartingTheirUnits(t *testing.T) {
	h := newInstanceHost(t)
	inst, _ := NewInstance("alice")
	h.put(inst.TmpfilesConf(), "d "+inst.ChannelDir()+"\n")
	h.running[inst.Unit()] = true
	if err := h.host.RefreshEvents(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"systemd-tmpfiles --create " + EventsTmpfilesConf}
	if !slices.Equal(h.calls, want) {
		t.Fatalf("ran %v, want %v", h.calls, want)
	}
	if got := h.read(EventsTmpfilesConf); !strings.Contains(got, "d /var/spool/qhost-events/alice 2770 alice qhost -\n") {
		t.Fatalf("rule %q", got)
	}
	if info, err := os.Stat(filepath.Join(h.root, "var/spool/qhost-events/alice")); err != nil || !info.IsDir() {
		t.Fatalf("folder: %v %v", info, err)
	}
	h.calls = nil
	if err := h.host.RefreshEvents(context.Background()); err != nil || len(h.calls) != 0 {
		t.Fatalf("a repeat ran %v, err %v", h.calls, err)
	}
}

func TestRefreshEventsSetsNothingUpWithoutAService(t *testing.T) {
	h := newInstanceHost(t)
	if err := h.host.RefreshEvents(context.Background()); err != nil || len(h.calls) != 0 || h.host.exists(EventsTmpfilesConf) {
		t.Fatalf("ran %v, err %v", h.calls, err)
	}
}
