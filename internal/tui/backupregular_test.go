package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

var regularNow = time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)

// regularOn is a backup that ran well last night, with three snapshots.
func regularOn() control.HostBackupResult {
	at := regularNow.Add(-11 * time.Hour)
	return control.HostBackupResult{Enabled: true, Target: "disk",
		Last: &control.HostBackupRun{Target: "disk", Finished: at, Seconds: 754, OK: true, Bytes: 48 << 30, Added: 312 << 20},
		Snapshots: []control.HostBackupSnapshot{
			{ID: "a1b2c3d4", Time: at, Bytes: 48 << 30, Added: 312 << 20},
			{ID: "e5f6a7b8", Time: at.Add(-24 * time.Hour), Bytes: 47 << 30, Added: 1 << 30},
			{ID: "c9d0e1f2", Time: at.Add(-48 * time.Hour)}},
		SnapshotsAt: &at,
		Check:       &control.HostBackupCheck{Target: "disk", Finished: regularNow.Add(-30 * time.Hour), Seconds: 95, OK: true, DataPercent: 5, FilesWanted: 5, FilesChosen: 5, FilesRestored: 5}}
}

func regularFailed() control.HostBackupResult {
	r := regularOn()
	r.Last = &control.HostBackupRun{Target: "disk", Finished: regularNow.Add(-2 * time.Hour), Seconds: 31, FailedStep: "backup",
		ServiceResult: "exit-code", Error: "repository is locked, the target /mnt/backup/restic is not reachable"}
	r.Notice = control.BackupNoticeFailed
	r.SnapshotsError = "the repository cannot be opened"
	r.Check = &control.HostBackupCheck{Target: "disk", Finished: regularNow.Add(-5 * time.Hour), Seconds: 12, FailedStep: "restore", ServiceResult: "exit-code",
		Error: "ciphertext verification failed", DataPercent: 5, FilesWanted: 5, FilesChosen: 5, FilesRestored: 3}
	return r
}

// regularModel is the Backups area on its regular backup page, with the targets of testBackupTargets and the reading res.
func regularModel(t *testing.T, lang i18n.Lang, width, rows int, res control.HostBackupResult) (*Model, *fakeRoot) {
	t.Helper()
	m, f := backupModel(t, lang, width, rows, testBackupTargets(t), placeholderBackupKey)
	m.loc, m.now = time.UTC, func() time.Time { return regularNow }
	m.bk.reg.src = func(context.Context) (control.HostBackupResult, error) { return res, nil }
	send(m, "tab:backups/regular", "down") // down leaves the tab line for the content
	return m, f
}

func TestRegularBackupPageShowsTheLastRunAndTheSnapshots(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	screen := shown(m)
	for _, want := range []string{"switched on", "Target: disk", "Time: sun 01:00 UTC", "ended well at 2026-03-04 01:00",
		"took 12m34s", "read 48.0 GiB", "312.0 MiB of it new data", "Weekly check: ended well", "read 5% of the data and restored 5 of 5", "a1b2c3d4", "switch on", "run now", "switch off"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, screen)
		}
	}
}

func TestRegularBackupPageNamesWhatFailed(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 60, regularFailed())
	openCards(m)
	screen := flat(m.render())
	for _, want := range []string{"failed at 2026-03-04 10:00", "in the step backup", "repository is locked", "Weekly check: FAILED", "in the step restoring the files (restore)", "3 of 5 chosen", "Check error: ciphertext verification failed", "did not end well",
		"The list was not refreshed by the last run: the repository cannot be opened"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, screen)
		}
	}
}

func TestRegularBackupPageUnreadableSaysWhy(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	m.bk.reg.src = func(context.Context) (control.HostBackupResult, error) {
		return control.HostBackupResult{}, errors.New("no host service")
	}
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "The regular backup cannot be read. no host service.") {
		t.Fatalf("no reason:\n%s", screen)
	}
}

func TestRegularBackupSwitchOnChoosesTheTargetAndAsksWithTheTimeOfTheSchedule(t *testing.T) {
	m, f := regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	f.report = appliedReport(hostchange.ActionBackupEnable)
	send(m, "E")
	if m.set.form == nil || m.set.form.kind != formBackupEnable {
		t.Fatalf("no form: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, "pick:next", "ctrl+s")
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "to the target offsite") ||
		!strings.Contains(screen, "file-write /etc/systemd/system/qhost-backup.service") || !strings.Contains(screen, "at sun 01:00 UTC") {
		t.Fatalf("the question lacks the target, the time or the command:\n%s", screen)
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionBackupEnable, "offsite", "sun", "01:00", "UTC"}; !slices.Equal(args[len(args)-len(want):], want) {
		t.Fatalf("arguments %q", args)
	}
}

func TestRegularBackupSwitchOffAndRunNowNeedASwitchedOnBackup(t *testing.T) {
	m, f := regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	send(m, "D")
	if m.modal != nil || !strings.Contains(toldNotice(m), "not switched on") {
		t.Fatalf("off asked on a backup that is off: %q", toldNotice(m))
	}
	m, f = regularModel(t, i18n.German, wideWidth, 40, regularOn())
	f.report = appliedReport(hostchange.ActionBackupRun)
	send(m, "B")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Backup an das Ziel disk") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	if args := f.lastArgs(t); args[len(args)-1] != hostchange.ActionBackupRun {
		t.Fatalf("arguments %q", args)
	}
	f.report = appliedReport(hostchange.ActionBackupDisable)
	send(m, "esc", "D", "y")
	if args := f.lastArgs(t); args[len(args)-1] != hostchange.ActionBackupDisable {
		t.Fatalf("arguments %q", args)
	}
}

func TestRegularBackupNeedsATargetFirst(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	m.bk.st = backuptarget.NewState()
	send(m, "E")
	if m.set.form != nil || !strings.Contains(toldNotice(m), "Set up a backup target") {
		t.Fatalf("a form opened without a target: %q", toldNotice(m))
	}
}

func TestOverviewWarnsWhileTheRegularBackupFailsIsMissingOrStale(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.loc = time.UTC
	for notice, want := range map[string]string{"missing": "no result of a backup run yet", "failed": "the last backup failed",
		"stale": "the last backup is too old"} {
		alertsMsg{alertsRead{oomRead: true, backup: notice}}.applyTo(m)
		hints := m.hostHints()
		if len(hints) != 1 || hints[0].key != backupKey || !strings.Contains(hints[0].word, want) || hints[0].area != areaBackups {
			t.Fatalf("%s: hints %+v", notice, hints)
		}
	}
	alertsMsg{alertsRead{oomRead: true}}.applyTo(m)
	if hints := m.hostHints(); len(hints) != 0 {
		t.Fatalf("a warning stays after the notice went: %+v", hints)
	}
}

func TestGoldenBackupRegular(t *testing.T) {
	for name, res := range map[string]control.HostBackupResult{"ok": regularOn(), "failed": regularFailed(), "off": {}} {
		goldenRegular(t, "backups.regular."+name, res, nil)
	}
	goldenRegular(t, "backups.regular.enable", control.HostBackupResult{}, []string{"E"})
	goldenRegular(t, "backups.regular.ask", regularOn(), []string{"B"})
}

func goldenRegular(t *testing.T, prefix string, res control.HostBackupResult, keys []string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(prefix+"."+name+"."+size, func(t *testing.T) {
				m, _ := regularModel(t, lang, dim[0], dim[1], res)
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestRegularBackupPageShowsForeignBackupsAndWhatNeedsSudo(t *testing.T) {
	for lang, wants := range map[i18n.Lang][]string{
		i18n.English: {"exist but Qatlas Host does not run: 2", "restic, started by cron /etc/cron.d/backup, repository /srv/repo, schedule @daily, last run -",
			"borg, started by timer borg.timer", "Only root can read these places: /var/spool/cron/crontabs.", "until you take one over"},
		i18n.German: {"die es gibt und die Qatlas Host nicht führt: 2", "gestartet über cron /etc/cron.d/backup", "Nur root kann diese Orte lesen: /var/spool/cron/crontabs."},
	} {
		m, _ := regularModel(t, lang, wideWidth, 40, regularOn())
		m.bk.reg.foreignSrc = func() backupforeign.Result {
			return backupforeign.Result{Findings: []backupforeign.Finding{
				{ID: "aa", Tool: "restic", Trigger: backupforeign.TriggerCron, Source: "/etc/cron.d/backup", Repository: "/srv/repo", Schedule: "@daily"},
				{ID: "bb", Tool: "borg", Trigger: backupforeign.TriggerTimer, Source: "borg.timer", LastRun: "2026-03-04T01:00:00Z"}},
				Unreadable: []string{"/var/spool/cron/crontabs"}}
		}
		send(m, "R")
		screen := flat(m.render())
		for _, want := range wants {
			if !strings.Contains(screen, want) {
				t.Errorf("%v: the page lacks %q:\n%s", lang, want, screen)
			}
		}
	}
}

func TestRegularBackupPageSaysNothingWhenNothingIsFound(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	m.bk.reg.foreignSrc = func() backupforeign.Result { return backupforeign.Result{Findings: []backupforeign.Finding{}} }
	send(m, "R")
	if screen := flat(m.render()); strings.Contains(screen, "Qatlas Host does not run") {
		t.Errorf("a line about nothing:\n%s", screen)
	}
}

func TestRegularBackupPageNamesTheStacksWhoseDumpFailed(t *testing.T) {
	res := regularOn()
	res.Last.DumpsFailed = []string{"shop/db", "wiki"}
	m, _ := regularModel(t, i18n.English, wideWidth, 40, res)
	if screen := flat(m.render()); !strings.Contains(screen, "No dump of: shop/db, wiki") {
		t.Fatalf("the page does not name the failed dumps:\n%s", screen)
	}
}

func TestRegularBackupPageTellsTheCheckThatHasNotRunOrNeededNoRestore(t *testing.T) {
	res := regularOn()
	res.Check = nil
	m, _ := regularModel(t, i18n.German, wideWidth, 40, res)
	if screen := flat(m.render()); !strings.Contains(screen, "Wöchentliche Prüfung: noch keine") {
		t.Errorf("no word on the check:\n%s", screen)
	}
	res.Check = &control.HostBackupCheck{Finished: regularNow, OK: true, Skipped: true, DataPercent: 5}
	m, _ = regularModel(t, i18n.English, wideWidth, 40, res)
	if screen := flat(m.render()); !strings.Contains(screen, "There was no snapshot yet") {
		t.Errorf("no word on the skipped restore:\n%s", screen)
	}
}

// standInRestore replaces the plans of listing and restoring, which read the list of the targets of the host.
func standInRestore(t *testing.T, m *Model) {
	t.Helper()
	r := hostchange.NewRegistry()
	for id, argv := range map[string][]string{hostchange.ActionBackupBrowse: {"restic", "ls"},
		hostchange.ActionBackupRestoreFiles: {"cp", "-a", "--remove-destination", "-T"}} {
		if err := r.Register(hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "demo", Commands: []hostchange.Command{{Argv: argv}}, NotReversible: "demo"}, nil
		}}); err != nil {
			t.Fatal(err)
		}
	}
	m.hostReg = r
}

func TestRegularBackupRestoreAsksWithThePathAndTheSnapshotAndNeedsOne(t *testing.T) {
	m, f := regularModel(t, i18n.English, wideWidth, 40, control.HostBackupResult{})
	send(m, "F")
	if m.set.form != nil || m.modal != nil {
		t.Fatalf("a restore was offered without a snapshot:\n%s", m.render())
	}
	m, f = regularModel(t, i18n.English, wideWidth, 40, regularOn())
	standInRestore(t, m)
	f.report = appliedReport(hostchange.ActionBackupRestoreFiles)
	send(m, "F")
	if m.set.form == nil || m.set.form.kind != formBackupRestore {
		t.Fatalf("no form: %q %q\n%s", toldNotice(m), toldFailure(m), m.render())
	}
	send(m, seq(typed("/etc/hosts"), keys("ctrl+s"))...)
	screen := flat(m.render())
	if m.modal == nil || !strings.Contains(screen, "Restore /etc/hosts from the snapshot a1b2c3d4") || !strings.Contains(screen, "to its old place") ||
		!strings.Contains(screen, "cp -a --remove-destination") {
		t.Fatalf("the question lacks the path, the snapshot or the copy:\n%s", screen)
	}
	send(m, "y")
	args := f.lastArgs(t)
	if want := []string{hostchange.ActionBackupRestoreFiles, "disk", "a1b2c3d4", "/", "/etc/hosts"}; !slices.Equal(args[len(args)-len(want):], want) {
		t.Fatalf("arguments %q", args)
	}
}

func TestRegularBackupBrowseAsksToListTheSnapshot(t *testing.T) {
	m, f := regularModel(t, i18n.German, wideWidth, 40, regularOn())
	standInRestore(t, m)
	f.report = appliedReport(hostchange.ActionBackupBrowse)
	send(m, "b")
	if m.modal == nil || !strings.Contains(flat(m.render()), "Die Dateien des Stands a1b2c3d4 des Ziels disk auflisten") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	if args := f.lastArgs(t); args[len(args)-1] != "a1b2c3d4" {
		t.Fatalf("arguments %q", args)
	}
}

func TestRegularBackupPageListsTheScopeAndTheDescriptionOfTheHost(t *testing.T) {
	m, _ := regularModel(t, i18n.English, wideWidth, 40, regularOn())
	screen := flat(m.render())
	for _, want := range []string{"Every backup saves:", "/usr/local", "/var/spool/cron", "authorized_keys", "host.json", "leaves out the files of Qatlas Host"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the page lacks %q:\n%s", want, screen)
		}
	}
}
