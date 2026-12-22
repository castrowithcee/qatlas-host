package tui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

func pendingRestore() bool { return true }

func TestAnUnfinishedRestoreStartsOnTheOverviewAndOneKeyGoesOn(t *testing.T) {
	h := startedGuide(t, guided.StepCompare, guided.StepOldOff)
	m, _ := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	m.root, m.now = h.hook(), func() time.Time { return h.now }
	m.offerRestore(pendingRestore)
	has(t, m, "A restore of this host is not finished", "continue")
	if len(h.secrets) != 0 || h.runs != 0 {
		t.Fatal("something ran before the person asked")
	}
	send(m, "enter")
	has(t, m, "Step 5 of 18")
	if m.area != areaBackups || m.bk.page != bkWhole || m.bk.guide.open != guided.StepPackages {
		t.Errorf("area %s, page %s, step %q", m.area, m.bk.page, m.bk.guide.open)
	}
}

func TestNothingIsOfferedWithoutAnUnfinishedRestore(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.offerRestore(func() bool { return false })
	hasNot(t, m, "A restore of this host")
	if m.ov.key == restoreKey {
		t.Error("the line is selected")
	}
}

func TestTheFirstSetupOffersTheRestoreAndLeadsToItsPage(t *testing.T) {
	st := securedBasics()
	st.RestoreOffer, st.AreasOpen = true, false
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, &fakeSetup{st: st})
	has(t, m, "Does this server replace another one? Then restore its backup first", "Restore from a backup: open", "restore from a backup", "skip")
	send(m, "enter")
	if m.area != areaBackups || m.bk.page != bkWhole || len(f.reqs) == 0 {
		t.Errorf("area %s, page %s, %d commands", m.area, m.bk.page, len(f.reqs))
	}
	m, _ = setupModel(t, i18n.English, wideWidth, 40, 1001, &fakeSetup{st: st})
	send(m, "s")
	has(t, m, "The first setup is done", "Restore from a backup: skipped")
	hasNot(t, m, "Still open:")
	if m.fsOffered() == firstsetup.StepRestore {
		t.Error("a skipped offer comes again")
	}
}
