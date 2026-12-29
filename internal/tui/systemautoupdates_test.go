package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func autoSource(a pkgmgr.AutoUpdates, err error) func(context.Context) (pkgmgr.AutoUpdates, error) {
	return func(context.Context) (pkgmgr.AutoUpdates, error) { return a, err }
}

func demoAutoTimers(active string) []pkgmgr.TimerState {
	return []pkgmgr.TimerState{{Unit: "apt-daily.timer", Active: active, Enabled: "enabled"},
		{Unit: "apt-daily-upgrade.timer", Active: active, Enabled: "enabled"}}
}

// demoAutoForeign is a host that runs the system's service without qhost.
func demoAutoForeign() pkgmgr.AutoUpdates {
	return pkgmgr.AutoUpdates{Supported: true, Backend: "apt", Package: "unattended-upgrades", Installed: true, Active: true,
		Timers: demoAutoTimers("active"), Periodic: map[string]string{"Unattended-Upgrade": "1"}, PackageConfig: true}
}

func demoAutoOwn(reboot bool) pkgmgr.AutoUpdates {
	a := demoAutoForeign()
	a.Own, a.OwnTimer = &pkgmgr.AutoSettings{Select: pkgmgr.SelectAll, Reboot: reboot}, true
	return a
}

func demoAutoMissing() pkgmgr.AutoUpdates {
	return pkgmgr.AutoUpdates{Supported: true, Backend: "apt", Package: "unattended-upgrades", Timers: demoAutoTimers("inactive")}
}

// useAutoRegistry lets the confirmation plan the setup on an invented Debian host.
func useAutoRegistry(t *testing.T, m *Model) {
	t.Helper()
	r := hostchange.NewRegistry()
	host := hostchange.AutoHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}}}
	if err := hostchange.RegisterAutoUpdateActions(r, host); err != nil {
		t.Fatal(err)
	}
	m.hostReg = r
}

func TestAutoUpdatesSayInOneLineWhatWasFoundAndTheFormSaysItAll(t *testing.T) {
	for name, tc := range map[string]struct {
		auto       pkgmgr.AutoUpdates
		page, form []string
	}{
		"set up by Qatlas Host": {demoAutoOwn(true), []string{"set up by Qatlas Host: all updates, on Sunday at 05:00 (UTC), with restart."},
			[]string{"restarts by itself", "They start on Sunday at 05:00 (UTC)", "\"Updates of the host\""}},
		"there without Qatlas Host": {demoAutoForeign(), []string{"run without Qatlas Host, through unattended-upgrades."},
			[]string{"Already running here without Qatlas Host", "Set before Qatlas Host: the daily run is switched on",
				"Once set up, they start on Sunday at 05:00"}},
		"not installed": {demoAutoMissing(), []string{"Automatic updates are not set up."},
			[]string{"The system's service for them, unattended-upgrades, is not installed"}},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := systemModel(t, i18n.English, pageWidth, 40)
			m.autoSrc = autoSource(tc.auto, nil)
			toUpdatesPage(t, m, demoUpdates(), nil)
			page := flat(m.render())
			send(m, "e")
			form := flat(m.render())
			for i, screen := range []string{page, form} {
				for _, want := range [][]string{tc.page, tc.form}[i] {
					if !strings.Contains(screen, want) {
						t.Errorf("screen %d lacks %q:\n%s", i, want, screen)
					}
				}
			}
			if strings.Contains(page, "Set before") || strings.Contains(page, "of the schedule") {
				t.Errorf("the page says what belongs in the form:\n%s", page)
			}
		})
	}
}

func TestAutoUpdatesAskInPlainWordsAndRunTheSetup(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = appliedReport(hostchange.ActionUpdatesAutoSetup)
	m.autoSrc = autoSource(demoAutoMissing(), nil)
	useAutoRegistry(t, m)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "e", "ctrl+s")
	if m.modal == nil {
		t.Fatalf("no confirmation:\n%s", m.render())
	}
	tall(m)
	screen := shown(m)
	for _, want := range []string{"Set up automatic updates: security updates only,",
		"They start on Sunday at 05:00 (UTC)", "Qatlas Host writes three files of its own", "52qhost-unattended-upgrades", "The package unattended-upgrades is not installed. It is installed now"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the confirmation lacks %q:\n%s", want, screen)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"apply", "--confirm", "--output", "json", "--", hostchange.ActionUpdatesAutoSetup, "security", "no-reboot", "sun", "05:00", "UTC", "install"}
	if got := f.lastArgs(t); !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}

func TestAutoUpdatesPassInstallOnlyWhenThePackageIsMissing(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = appliedReport(hostchange.ActionUpdatesAutoSetup)
	m.autoSrc = autoSource(demoAutoForeign(), nil)
	useAutoRegistry(t, m)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "e", "ctrl+s")
	if screen := flat(m.render()); !strings.Contains(screen, "unattended-upgrades is already in use here. It stays in use") ||
		strings.Contains(screen, "is installed now") {
		t.Errorf("the takeover is not told apart from an installation:\n%s", screen)
	}
	send(m, "y")
	if got := f.lastArgs(t); slices.Contains(got, "install") {
		t.Fatalf("install passed for an installed package: %q", got)
	}
}

func TestAutoUpdatesRestartIsOffByDefaultAndAsksWithItsConsequences(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = appliedReport(hostchange.ActionUpdatesAutoSetup)
	m.autoSrc = autoSource(demoAutoForeign(), nil)
	useAutoRegistry(t, m)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "e", "down", "pick:next", "ctrl+s")
	screen := flat(m.render())
	for _, want := range []string{"restart when an update needs one?", "stops all services and all stacks",
		"window of the deployment"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the confirmation lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	if got := f.lastArgs(t); !slices.Contains(got, "reboot") {
		t.Fatalf("arguments %q lack reboot", got)
	}
}

func TestAutoUpdatesFormStartsFromWhatQhostSet(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.autoSrc = autoSource(demoAutoOwn(true), nil)
	toUpdatesPage(t, m, demoUpdates(), nil)
	send(m, "e")
	v := m.set.form.form.Values()
	if v[fieldAutoSelect].Choice != pkgmgr.SelectAll || v[fieldAutoReboot].Choice != choiceYes {
		t.Errorf("values %v, want all and yes", v)
	}
}

func TestAutoUpdatesAreNotOfferedWithoutAPackageManager(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, pkgmgr.Overview{Updates: []pkgmgr.Update{}}, nil)
	send(m, "e")
	if m.set.form != nil {
		t.Error("a form opened on a system without a package manager")
	}
}

func TestGoldenSystemAutoUpdates(t *testing.T) {
	for name, a := range map[string]pkgmgr.AutoUpdates{"own": demoAutoOwn(false), "missing": demoAutoMissing()} {
		goldenSystem(t, "system.updates.auto."+name, func(t *testing.T, m *Model) {
			m.autoSrc = autoSource(a, nil)
			toUpdatesPage(t, m, demoUpdates(), nil)
		})
	}
}

func TestGoldenSystemAutoUpdatesForm(t *testing.T) {
	goldenSystem(t, "system.updates.auto.form", func(t *testing.T, m *Model) {
		toUpdatesPage(t, m, demoUpdates(), nil)
		send(m, "e")
	})
}

func TestGoldenSystemAutoUpdatesConfirm(t *testing.T) {
	goldenSystem(t, "system.updates.auto.confirm", func(t *testing.T, m *Model) {
		m.autoSrc = autoSource(demoAutoMissing(), nil)
		useAutoRegistry(t, m)
		toUpdatesPage(t, m, demoUpdates(), nil)
		send(m, "e", "down", "pick:next", "ctrl+s")
	})
}

// A host whose package manager has no automatic updates lists its updates and says so, without the setup.
func TestAutoUpdatesSayUnsupportedOnAPackageManagerWithoutThem(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.autoSrc = autoSource(pkgmgr.AutoUpdates{Timers: []pkgmgr.TimerState{}}, nil)
	toUpdatesPage(t, m, demoUpdates(), nil)
	if screen := flat(m.render()); !strings.Contains(screen, "cannot set up automatic updates on this system yet") {
		t.Errorf("the page does not say so:\n%s", screen)
	}
	send(m, "e")
	if m.set.form != nil {
		t.Error("a form opened on a host without automatic updates")
	}
}
