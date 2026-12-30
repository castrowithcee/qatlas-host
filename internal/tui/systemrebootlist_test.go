package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// demoRebootMany is a restart asked for by many invented packages, several of them of the kernel.
func demoRebootMany() pkgmgr.Overview {
	ov := demoUpdates()
	ov.Reboot.Packages = []string{"dbus", "linux-image-7.0.0-30-generic", "libdemo1", "linux-image-7.0.0-31-generic",
		"linux-base", "gnome-shell", "libc6", "demo-a", "demo-b", "demo-c", "demo-d", "demo-e", "demo-f"}
	return ov
}

func TestRebootListHasAPackagePerLineAndGroupsTheKernels(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoRebootMany(), nil)
	if screen := m.render(); !strings.Contains(screen, "13 packages take effect only after a restart.") || strings.Contains(screen, "gnome-shell") {
		t.Fatalf("the page does not only count the packages:\n%s", screen)
	}
	send(m, "p")
	screen := m.render()
	for _, want := range []string{"- linux-image (2)", "    linux-image-7.0.0-30-generic", "    linux-image-7.0.0-31-generic", "- linux-base", "- gnome-shell"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list lacks %q:\n%s", want, screen)
		}
	}
	send(m, "enter")
	if m.modal != nil {
		t.Errorf("the list stays open:\n%s", m.render())
	}
}

func TestRebootListReachesEveryPackageOnALowScreen(t *testing.T) {
	m, _ := systemModel(t, i18n.English, 80, 24)
	ov := demoRebootMany()
	for i := range 60 {
		ov.Reboot.Packages = append(ov.Reboot.Packages, fmt.Sprintf("many%d", i))
	}
	toUpdatesPage(t, m, ov, nil)
	send(m, "p")
	for range 20 {
		m.render()
		send(m, "pgdown")
	}
	if screen := m.render(); !strings.Contains(screen, "- many59") {
		t.Fatalf("the last package cannot be reached:\n%s", screen)
	}
}

func TestTheButtonOfTheRestartAsksAsItsKeyDoes(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoRebootMany(), nil)
	m.mouseOn = true
	send(m, "B")
	want := m.render()
	if m.modal == nil {
		t.Fatalf("the key asks nothing:\n%s", want)
	}
	send(m, "n")
	clickOn(t, m, "Restart host (B)")
	if got := m.render(); m.modal == nil || got != want {
		t.Fatalf("the button asks:\n%s\nwant what the key asks:\n%s", got, want)
	}
}

// Every line above the table is one line at 100 columns, so the table keeps its height however many packages ask.
func TestUpdatesHintsAreOneLineAndTheTableKeepsItsRows(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		for name, days := range map[string][]string{"sun": {"sun"}, "six": {"mon", "tue", "wed", "thu", "fri", "sat"},
			"four": {"tue", "wed", "thu", "sat"}} {
			m, _ := systemModel(t, lang, 100, 40)
			for _, auto := range []pkgmgr.AutoUpdates{demoAutoOwn(true), demoAutoForeign(), demoAutoMissing()} {
				m.autoSrc = autoSource(auto, nil)
				p := &m.sys.upd
				p.ov, p.read = demoRebootMany(), true
				p.auto = autoPage{auto: auto, sched: ScheduleInfo{Zone: "Europe/Berlin",
					Places: []SchedulePlace{{Name: placeHostUpdates, Start: "05:00", Days: days}}}}
				for _, line := range m.updatesHead(100) {
					if strings.Contains(line, "\n") || lipgloss.Width(line) > 100 || strings.Contains(line, "…") {
						t.Errorf("%s %s: cut or too long: %q", lang, name, line)
					}
				}
			}
		}
	}
	m, _ := systemModel(t, i18n.English, 100, 14)
	toUpdatesPage(t, m, demoRebootMany(), nil)
	if screen := m.render(); !strings.Contains(screen, "libdemo1") || !strings.Contains(screen, "demo-server") {
		t.Errorf("the table lost its rows:\n%s", screen)
	}
}

func TestDayPhraseSaysTheDaysInWords(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	for want, days := range map[string][]string{
		"daily":                        {"mon", "tue", "wed", "thu", "fri", "sat", "sun"},
		"on weekdays":                  {"mon", "tue", "wed", "thu", "fri"},
		"daily except Sunday":          {"mon", "tue", "wed", "thu", "fri", "sat"},
		"on Monday and Friday":         {"fri", "mon"},
		"on Monday, Friday and Sunday": {"sun", "fri", "mon"},
	} {
		if got := m.dayPhrase(days); got != want {
			t.Errorf("%v: %q, want %q", days, got, want)
		}
	}
}
