package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// screenEditor is an editor the interface does not know, as a script that does nothing, in the folder of the run.
var screenEditor string

// screenArchive is a tar archive of two invented files that the import dialogs read. TestScreens writes it once into
// its temporary folder before the screens run, and the screens only read it.
var screenArchive string

// backupsOpen leads a person without root to the Backups area, whose targets come from state and whose sudo hook
// answers snapshots with the shared list and everything else as applied. A regular backup result opens its page.
func backupsOpen(state func(*testing.T) backuptarget.State, regular *control.HostBackupResult, steps func(*testing.T, *Model)) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		f := &fakeRoot{reports: func(argv []string) string {
			if slices.Contains(argv, "snapshots") {
				return sharedSnapshotsReport
			}
			return appliedReport(hostchange.ActionBackupAddTarget)
		}}
		m.root = f.hook()
		st := state(t)
		m.bk.src = func() (backuptarget.State, error) { return st, nil }
		m.loc, m.now = time.UTC, func() time.Time { return regularNow }
		send(m, "go:backups")
		if regular != nil {
			res := *regular
			m.bk.reg.src = regularSource(res)
			send(m, "tab:backups/regular", "down")
		}
		steps(t, m)
	}
}

func noTargets(*testing.T) backuptarget.State { return backuptarget.NewState() }

// backupDialogCases are the dialogs and forms of the Backups area, on invented targets and snapshots.
func backupDialogCases() []screenCase {
	on := regularOn()
	off := control.HostBackupResult{}
	tap := func(k ...string) func(*testing.T, *Model) {
		return func(_ *testing.T, m *Model) { send(m, k...) }
	}
	return []screenCase{
		{id: "title:title.bktarget", window: true, open: backupsOpen(testBackupTargets, nil, tap("n"))},
		{id: "title:title.bkkey", window: true, open: backupsOpen(noTargets, nil, tap(seq(keys("n"), typed("usb"), keys("ctrl+s"), typed("/mnt/usb/restic"), keys("ctrl+s"))...))},
		{id: "title:title.bkshowkey", window: true, open: backupsOpen(testBackupTargets, nil, tap("s"))},
		{id: "title:title.bkkeyshown", window: true, open: func(t *testing.T, m *Model) {
			backupsOpen(testBackupTargets, nil, tap())(t, m)
			m.root = (&fakeRoot{report: `{"journal_id":"j1","action":"backup.show-key","result":"applied","key":"` + placeholderBackupKey + `"}`}).hook()
			send(m, "s", "y")
		}},
		{id: "title:title.bkattachkey", window: true, open: backupsOpen(testBackupTargets, nil, tap(toExistingKey()...))},
		{id: "title:title.bksnapshots", window: true, open: backupsOpen(testBackupTargets, nil, tap("b"))},
		{id: "title:title.bkadopt", window: true, open: backupsOpen(testBackupTargets, &off, adoptSteps("W"))},
		{id: "title:title.bkaccess", window: true, open: backupsOpen(testBackupTargets, &off,
			adoptSteps(seq(keys("W", "down"), typed("old"), keys("ctrl+s"))...))},
		{id: "title:title.bkadoptkey", window: true, open: backupsOpen(testBackupTargets, &off,
			adoptSteps(seq(keys("W", "down"), typed("old"), keys("ctrl+s"), typed("/srv/repo"), keys("ctrl+s"))...))},
		{id: "title:title.bkenable", window: true, open: backupsOpen(testBackupTargets, &off, tap("E"))},
		{id: "title:title.bkexport", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			standInArchive(t, m, nil)
			send(m, "X")
		})},
		{id: "title:title.bkimport", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			standInArchive(t, m, nil)
			send(m, "I")
		})},
		{id: "title:title.bkimportpick", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			standInArchive(t, m, nil)
			send(m, "I")
			send(m, typed(screenArchive)...)
			send(m, "ctrl+s")
		})},
		{id: "title:title.bkrestack", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			standInRestoreStack(t, m, []string{"way=dump", "folder=/srv/stacks/shop/data", "volume=shop_db", "dump=postgresql/db/db.sql"}, nil)
			send(m, "s")
		})},
		{id: "title:title.bkcompare", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			m.root = (&fakeRoot{report: compareReport}).hook()
			send(m, "P", "y")
		})},
		{id: "title:title.bkrestore", window: true, open: backupsOpen(testBackupTargets, &on, func(t *testing.T, m *Model) {
			standInRestore(t, m)
			send(m, "F")
		})},
	}
}

// adoptSteps finds the backup of another tool and presses keys on its form.
func adoptSteps(k ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		m.bk.reg.foreignSrc = func() backupforeign.Result {
			return backupforeign.Result{Findings: []backupforeign.Finding{
				{ID: "aa0123456789", Tool: "restic", Trigger: backupforeign.TriggerCron, Source: "/etc/cron.d/backup", Repository: "/srv/repo"},
				{ID: "bb0123456789", Tool: "borg", Trigger: backupforeign.TriggerTimer, Source: "borg.timer"}}}
		}
		send(m, "R")
		send(m, k...)
	}
}
