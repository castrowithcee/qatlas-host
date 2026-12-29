package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// demoUpdates is an invented overview: one security update, one normal, one held back, a list of two days and a
// restart due.
func demoUpdates() pkgmgr.Overview {
	return pkgmgr.Overview{Supported: true, Backend: "apt", ListUpdated: time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),
		ListAge: 50 * time.Hour,
		Reboot:  pkgmgr.Reboot{Required: true, Reason: "file", Packages: []string{"linux-image-demo"}},
		Updates: []pkgmgr.Update{
			{Package: "libdemo1", Installed: "1.2.3-1", Available: "1.2.4-1", Security: true},
			{Package: "demo-tools", Installed: "2.0-1", Available: "2.1-1"},
			{Package: "demo-server", Installed: "3.1-2", Available: "3.2-1", Held: true, HeldReason: pkgmgr.HeldPhased},
		}}
}

// toUpdatesPage opens the updates page of the System area, which reads what src returns.
func toUpdatesPage(t *testing.T, m *Model, ov pkgmgr.Overview, err error) {
	t.Helper()
	m.updatesSrc = func(context.Context) (pkgmgr.Overview, error) { return ov, err }
	if m.autoSrc == nil {
		m.autoSrc = autoSource(demoAutoForeign(), nil)
	}
	m.setZone(kittui.ZoneSubtabs)
	// Left from the first tab wraps to the last, the profiles; services, control stations and updates come before.
	send(m, "left", "left", "left", "left")
	if m.sys.page != pageUpdates {
		t.Fatalf("page %s, want the updates page", m.sys.page)
	}
	send(m, "down")
}

func TestUpdatesShowSecurityFirstHeldWithReasonAndTheAgeOfTheList(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, demoUpdates(), nil)
	screen := m.render()
	for _, want := range []string{"libdemo1", "1.2.3-1", "1.2.4-1", "security", "held back: rolled out in stages",
		"refreshed 2 days ago", "The host needs a restart.", "1 package takes effect only after a restart."} {
		if !strings.Contains(screen, want) {
			t.Errorf("the updates page lacks %q:\n%s", want, screen)
		}
	}
	if strings.Index(screen, "libdemo1") > strings.Index(screen, "demo-tools") || strings.Index(screen, "demo-tools") > strings.Index(screen, "demo-server") {
		t.Errorf("the order is not security, normal, held:\n%s", screen)
	}
}

func TestUpdatesSaySoOnASystemWithoutBackend(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, pkgmgr.Overview{Updates: []pkgmgr.Update{}}, nil)
	if screen := m.render(); !strings.Contains(screen, "Updates are not supported on this system yet.") {
		t.Errorf("no word that updates are unsupported:\n%s", screen)
	}
}

func TestUpdatesShowAFailedRead(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	toUpdatesPage(t, m, pkgmgr.Overview{}, errors.New("apt is broken"))
	if screen := flat(m.render()); !strings.Contains(screen, "The updates cannot be read. apt is broken") {
		t.Errorf("the failure is not shown:\n%s", screen)
	}
}

// noListOverview is what a fresh host of the RHEL family answers before its package lists were ever loaded.
func noListOverview() (pkgmgr.Overview, error) {
	return pkgmgr.Overview{Supported: true, Backend: "dnf", Updates: []pkgmgr.Update{}}, &pkgmgr.NoListError{Source: "demo-baseos"}
}

func TestUpdatesNameTheSourceWithoutAListAndOfferTheRefresh(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	ov, err := noListOverview()
	toUpdatesPage(t, m, ov, err)
	screen := m.render()
	for _, want := range []string{"demo-baseos is not loaded yet", "refresh list", "Automatic updates"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the updates page lacks %q:\n%s", want, screen)
		}
	}
	for _, never := range []string{"No updates are available", "cannot be read", "install all"} {
		if strings.Contains(screen, never) {
			t.Errorf("the updates page shows %q:\n%s", never, screen)
		}
	}
	send(m, "I")
	if strings.Contains(m.render(), "as listed below?") {
		t.Errorf("an install was offered without a package list:\n%s", m.render())
	}
	m.updatesSrc = func(context.Context) (pkgmgr.Overview, error) { return demoUpdates(), nil }
	send(m, "R")
	if screen := m.render(); strings.Contains(screen, "demo-baseos") || !strings.Contains(screen, "libdemo1") {
		t.Errorf("the page keeps the missing list after a read that worked:\n%s", screen)
	}
}

func TestGoldenSystemUpdatesWithoutAList(t *testing.T) {
	goldenSystem(t, "system.updates.nolist", func(t *testing.T, m *Model) {
		ov, err := noListOverview()
		toUpdatesPage(t, m, ov, err)
	})
}

func TestGoldenSystemUpdates(t *testing.T) {
	goldenSystem(t, "system.updates", func(t *testing.T, m *Model) { toUpdatesPage(t, m, demoUpdates(), nil) })
}

func TestGoldenSystemUpdatesUnsupported(t *testing.T) {
	goldenSystem(t, "system.updates.unsupported", func(t *testing.T, m *Model) {
		toUpdatesPage(t, m, pkgmgr.Overview{Updates: []pkgmgr.Update{}}, nil)
	})
}

// toUpdatesPageAgain reads the shown updates page anew, which now finds ov.
func toUpdatesPageAgain(m *Model, ov pkgmgr.Overview) {
	m.updatesSrc = func(context.Context) (pkgmgr.Overview, error) { return ov, nil }
	send(m, "R")
}
