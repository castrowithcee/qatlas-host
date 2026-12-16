package backuprun

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
)

// The units of the weekly check of the backups. qhost writes them together with the units of the regular backup and
// removes them together; the system starts them, never qhost.
const (
	CheckServiceUnit = "qhost-backup-check.service"
	CheckTimerUnit   = "qhost-backup-check.timer"
	CheckServicePath = "/etc/systemd/system/" + CheckServiceUnit
	CheckTimerPath   = "/etc/systemd/system/" + CheckTimerUnit
	// CheckCacheDir is the cache folder of the check (CacheDirectory=): the cache of the tool, the files of a run and
	// the private folder the files are restored into, 0700.
	CheckCacheDir = "/var/cache/qhost-backup-check"
	// CheckStateDir is the state folder of the check (StateDirectory=), 0755, with the result of the last run.
	CheckStateDir = "/var/lib/qhost-backup-check"
	// CheckResultPath is the result of the last run: root:qhost, 0640, readable by the host service.
	CheckResultPath = CheckStateDir + "/result"

	// checkCalendar is the time of the timer: once a week, on a day of its own. A turn in the line of heavy tasks
	// keeps the run from a backup, whatever the place of the backup is.
	checkCalendar = "Sun *-*-* 04:00:00"
	// checkStartLimit bounds the start of a run, the wait for its turn included.
	checkStartLimit = "12h"
)

// CheckHeavyTurn is the turn of the check in the line of heavy tasks. It is not the turn of the backup: two units
// that want the same turn would run together once it is taken, and the check must never run beside a backup.
var CheckHeavyTurn = ownunits.Instance(ownunits.HeavyTurn, ownunits.BackupCheckTurn)

var hostCheckLayout = layout{cache: CheckCacheDir, state: CheckStateDir, group: "qhost"}

// restore is the private folder the check restores into.
func (l layout) restore() string { return l.cache + "/restore" }

// CheckTimer is the timer unit that starts the check once a week, and after a start missed while the host was off.
func CheckTimer() string {
	return "# Written by qhost. It starts the weekly check of the backups of the host.\n" +
		"[Unit]\nDescription=qhost weekly check of the backups of the host\n\n" +
		"[Timer]\nOnCalendar=" + checkCalendar + "\nRandomizedDelaySec=1h\nPersistent=true\n\n" +
		"[Install]\nWantedBy=timers.target\n"
}

// CheckService is the service unit of the weekly check for the settings s and their target t. It runs as root in a
// sandbox that writes only its own cache and state folders and reaches only the target as far as systemd can
// express it; it takes no lock in the repository, so a folder of the host stays read-only for it. The credentials of
// the target reach the tool only through LoadCredentialEncrypted=, the same encrypted files the backup uses.
func CheckService(s Settings, t backuptarget.Target) (string, error) {
	return hostCheckLayout.checkService(s, t)
}

func (l layout) checkService(s Settings, t backuptarget.Target) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	if s.Target == "" {
		return "", errors.New("no target is chosen for the regular backup")
	}
	if err := t.Validate(); err != nil {
		return "", err
	}
	what := "restic reads a part of the data,"
	if t.Program() == backuptarget.ToolBorg {
		what = "borg checks the repository,"
	}
	w := &unitWriter{}
	w.line("# Written by qhost. The weekly check of the backups of the host to the target "+s.Target+": "+what,
		"# then restores a few random files of the last snapshot into a private folder, verifies them and deletes them.",
		"[Unit]", "Description=qhost weekly check of the backups of the host to the target "+s.Target,
		"# Before the first backup ran there is nothing to check.", "ConditionPathExists="+ResultPath,
		"Wants="+CheckHeavyTurn, "After="+CheckHeavyTurn)
	limits := network(t)
	if limits.remote {
		w.line("Wants=network-online.target", "After=network-online.target")
	}
	w.line("", "[Service]", "Type=oneshot", "TimeoutStartSec="+checkStartLimit)
	repo := backuptarget.Repo{Name: s.Target, Target: t, Dir: backuptarget.CredentialFolder(CheckServiceUnit), Cache: l.cache, ReadOnly: true}
	credentials(w, repo)
	w.line("CacheDirectory=qhost-backup-check", "CacheDirectoryMode=0700", "StateDirectory=qhost-backup-check",
		"StateDirectoryMode=0755", "UMask=0077", "Nice=10", "IOSchedulingClass=idle")
	l.checkSteps(w, s, repo)
	w.line(checkSandbox()...)
	w.line(limits.lines...)
	return w.text()
}

// ChecksOwnHost reports whether the content of the check service looks only at the snapshots of this host; a unit an
// earlier release wrote does not.
func ChecksOwnHost(unit string) bool { return strings.Contains(unit, "uname -n") }

// checkSteps writes the commands of a run: the start, the check of the data, the choice of the files, the restore with
// verification and, at the end, whatever happened, the result.
func (l layout) checkSteps(w *unitWriter, s Settings, repo backuptarget.Repo) {
	sh := []string{"/bin/sh", "-c"}
	capture := func(step, out string) []string { return append(sh, l.captureScript(), step, out) }
	base, program, pick, restore := repo.Base(), selectProgram, l.selectScript(), l.restoreScript()
	if repo.Target.Program() == backuptarget.ToolBorg {
		program, pick, restore = borgSelectProgram, l.borgSelectScript(), l.borgRestoreScript()
	}
	w.exec("ExecStartPre=", append(sh, l.checkInitScript())...)
	w.exec("ExecStart=", append(capture(stepCheck, l.run()+"/check.out"), repo.Check(s.CheckData())...)...)
	selectCmd := append(append(sh, pick, stepSelect, strconv.Itoa(s.CheckFileCount()), program), base...)
	w.exec("ExecStart=", append(capture(stepSelect, "/dev/null"), selectCmd...)...)
	w.exec("ExecStart=", append(capture(stepRestore, l.run()+"/restore.out"), append(append(sh, restore, stepRestore), base...)...)...)
	w.exec("ExecStopPost=", append(sh, l.checkResultScript(), "result", s.Target, strconv.Itoa(repo.Target.DataPercent(s.CheckData())),
		strconv.Itoa(s.CheckFileCount()))...)
}

// checkSandbox is the sandbox of the backup with what the check needs instead: it reads nothing of the host and
// restores files of every owner and mode into its own folder, so it may change owners (CAP_CHOWN, CAP_FOWNER,
// CAP_SETFCAP), set the mode of a setuid file, and delete what it restored whoever owns it (CAP_DAC_OVERRIDE).
func checkSandbox() []string {
	out := slices.DeleteFunc(slices.Clone(sandbox), func(l string) bool {
		return l == "RestrictSUIDSGID=yes" || strings.HasPrefix(l, "CapabilityBoundingSet=") || strings.HasPrefix(l, "ProtectHome=")
	})
	return append(out, "CapabilityBoundingSet=CAP_CHOWN CAP_FOWNER CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_SETFCAP", "ProtectHome=yes")
}
