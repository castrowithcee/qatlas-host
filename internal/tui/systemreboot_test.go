package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func needsRestart(pkgs ...string) rebootState {
	return rebootState{read: true, r: pkgmgr.Reboot{Required: true, Reason: "file", Packages: pkgs}}
}

func TestOverviewHintNamesTheRestartAlsoWithoutDeployment(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.deploy, m.choice = &fakeDeploy{hidden: true}, AreaInfo{On: false, Chosen: true}
	if hints := m.overviewHints(nil); len(hints) != 0 {
		t.Fatalf("hints without a restart: %+v", hints)
	}
	m.reboot = needsRestart("libdemo1", "demo-a", "demo-b", "demo-c")
	hints := m.overviewHints(nil)
	if len(hints) != 1 || hints[0].key != rebootKey || !strings.Contains(hints[0].word, "needed: libdemo1, demo-a, demo-b and 1 more") {
		t.Fatalf("hints: %+v", hints)
	}
	if screen := flat(m.render()); !strings.Contains(screen, "Host restart") || !strings.Contains(screen, "libdemo1") {
		t.Fatalf("the Overview does not show the hint:\n%s", screen)
	}
}

func TestRestartHintOpensTheUpdatesPage(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.reboot = needsRestart("libdemo1")
	m.updatesSrc = func(context.Context) (pkgmgr.Overview, error) { return demoUpdates(), nil }
	selectKey(t, m, rebootKey)
	send(m, "enter")
	if m.area != areaSystem || m.sys.page != pageUpdates {
		t.Fatalf("area %s page %s", m.area, m.sys.page)
	}
}

func TestUpdatesRestartAsksNamesTheStopAndRunsTheRootAction(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "B")
	screen := flat(m.render())
	for _, want := range []string{"Restart the host?", "Every service and every stack stops", "cannot be undone", "shutdown -r +1"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "n")
	if len(f.reqs) != 0 {
		t.Fatal("a cancelled restart asked for a command")
	}
	send(m, "B", "y")
	got := f.lastArgs(t)
	if want := []string{"apply", "--confirm", "--output", "json", "--", hostchange.ActionHostReboot}; !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}

func TestUpdatesWithoutANeededRestartHaveNoRestartKey(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	ov := demoUpdates()
	ov.Reboot = pkgmgr.Reboot{}
	toUpdatesPage(t, m, ov, nil)
	send(m, "B")
	if len(f.reqs) != 0 || strings.Contains(flat(m.render()), "Restart the host?") {
		t.Fatal("the restart was offered without a need")
	}
}

func TestOnlyChannelsOfTheHostOfferTheRebootEvent(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.set.page = pageNotify
	if slices.Contains(m.channelEvents(), "reboot-required") {
		t.Error("a deploy service channel offers reboot-required")
	}
	m.set.page = pageHostNotify
	if !slices.Contains(m.channelEvents(), "reboot-required") {
		t.Error("a channel of the host lacks reboot-required")
	}
}
