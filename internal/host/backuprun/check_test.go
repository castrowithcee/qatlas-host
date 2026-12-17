package backuprun

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// checkLayout is the layout of the check below a temporary folder, with a restic that answers from files.
func checkLayout(t *testing.T) (l layout, restic string, fake string) {
	t.Helper()
	l = testLayout(t)
	fake = t.TempDir()
	restic = filepath.Join(fake, "restic")
	script := `#!/bin/sh
case "$*" in *"--host $(uname -n)"*) ;; *) echo "not limited to this host: $*" >&2; exit 1 ;; esac
case "$1" in
snapshots) cat "$FAKE/snapshots" ;;
ls) cat "$FAKE/ls" ;;
restore) [ ! -e "$FAKE/restore-fails" ] || { echo "Fatal: ciphertext verification failed" >&2; exit 1; }
  shift; target=; incs=
  while [ $# -gt 0 ]; do case "$1" in --target) target=$2; shift ;; --include) incs="$incs $2"; shift ;; esac; shift; done
  [ ! -e "$FAKE/restore-nothing" ] || exit 0
  for p in $incs; do mkdir -p "$target$(dirname "$p")"; echo data > "$target$p"; done ;;
esac
`
	if err := os.WriteFile(restic, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE", fake)
	return l, restic, fake
}

func node(typ, path string) string {
	name := path[strings.LastIndex(path, "/")+1:]
	return `{"name":"` + name + `","type":"` + typ + `","path":"` + path + `","uid":0,"gid":0,"size":4,"mode":420,"struct_type":"node"}` + "\n"
}

func writeFake(t *testing.T, fake, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(fake, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func listing() string {
	return `{"time":"2030-01-02T03:04:05Z","tree":"abc","struct_type":"snapshot"}` + "\n" +
		node("dir", "/etc") + node("file", "/etc/a.conf") + node("file", "/etc/b.conf") + node("file", "/home/u/c.txt") +
		node("file", "/etc/star*") + node("file", "/etc/br[x]") + node("file", `/etc/q\"uote`) + node("symlink", "/etc/link")
}

func runCheckSteps(t *testing.T, l layout, restic string, files string) error {
	t.Helper()
	mustSh(t, l.checkInitScript())
	if out, err := sh(t, l.captureScript(), stepSelect, "/dev/null", "/bin/sh", "-c", l.selectScript(), stepSelect, files, selectProgram, restic); err != nil {
		t.Fatalf("select: %v: %s", err, out)
	}
	_, err := sh(t, l.captureScript(), stepRestore, l.run()+"/restore.out", "/bin/sh", "-c", l.restoreScript(), stepRestore, restic)
	return err
}

func readCheckResult(t *testing.T, l layout) CheckResult {
	t.Helper()
	r, ok, err := ReadCheckResult(l.result())
	if err != nil || !ok {
		t.Fatalf("result: %v %v", ok, err)
	}
	for _, p := range []string{l.run(), l.restore()} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	return r
}

func TestTheCheckRestoresOnlyPlainFilesOfTheLastSnapshotAndDeletesThemAfterwards(t *testing.T) {
	l, restic, fake := checkLayout(t)
	writeFake(t, fake, "snapshots", `[{"id":"0123abcd"}]`)
	writeFake(t, fake, "ls", listing())
	if err := runCheckSteps(t, l, restic, "10"); err != nil {
		t.Fatal(err)
	}
	chosen, _ := os.ReadFile(l.run() + "/selected")
	got := strings.Fields(string(chosen))
	slices.Sort(got)
	if want := []string{"/etc/a.conf", "/etc/b.conf", "/home/u/c.txt"}; !slices.Equal(got, want) {
		t.Errorf("chosen %q, want %q: no directory, link, wildcard, bracket or escaped name", got, want)
	}
	if _, err := os.Stat(l.restore() + "/home/u/c.txt"); err != nil {
		t.Errorf("a chosen file is not restored: %v", err)
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "5", "10")
	r := readCheckResult(t, l)
	if !r.OK() || r.RestoreSkipped() || r.Target != "disk" || r.DataPercent != 5 || r.FilesWanted != 10 || r.FilesChosen != 3 ||
		r.FilesRestored != 3 || r.Error != "" || r.Started.IsZero() {
		t.Errorf("result %+v", r)
	}
}

func TestTheCheckChoosesNoMoreFilesThanWanted(t *testing.T) {
	l, restic, fake := checkLayout(t)
	writeFake(t, fake, "snapshots", `[{"id":"0123abcd"}]`)
	writeFake(t, fake, "ls", listing())
	if err := runCheckSteps(t, l, restic, "2"); err != nil {
		t.Fatal(err)
	}
	if chosen, _ := os.ReadFile(l.run() + "/selected"); len(strings.Fields(string(chosen))) != 2 {
		t.Errorf("chosen %q, want 2 files", chosen)
	}
}

func TestWithoutASnapshotOnlyTheDataIsCheckedAndTheResultSaysSo(t *testing.T) {
	l, restic, fake := checkLayout(t)
	writeFake(t, fake, "snapshots", "[]")
	if err := runCheckSteps(t, l, restic, "5"); err != nil {
		t.Fatal(err)
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "5", "5")
	if r := readCheckResult(t, l); !r.OK() || !r.RestoreSkipped() || r.FilesRestored != 0 {
		t.Errorf("result %+v", r)
	}
}

func TestAFailedRestoreIsAnAlarmAndStillDeletesWhatWasRestored(t *testing.T) {
	for name, tc := range map[string]struct{ marker, want string }{
		"restic fails":            {"restore-fails", "ciphertext verification failed"},
		"restic restores nothing": {"restore-nothing", "fewer files were restored"},
	} {
		l, restic, fake := checkLayout(t)
		writeFake(t, fake, "snapshots", `[{"id":"0123abcd"}]`)
		writeFake(t, fake, "ls", listing())
		writeFake(t, fake, tc.marker, "")
		if err := runCheckSteps(t, l, restic, "3"); err == nil {
			t.Fatalf("%s: the restore ended well", name)
		}
		mustSh(t, l.checkResultScript(), "result", "disk", "5", "3")
		r := readCheckResult(t, l)
		if r.OK() || r.FailedStep != stepRestore || !strings.Contains(r.Error, tc.want) {
			t.Errorf("%s: result %+v", name, r)
		}
	}
}

func TestACheckThatFailsIsNamedAndRestoresNothing(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.checkInitScript())
	if _, err := sh(t, l.captureScript(), stepCheck, l.run()+"/check.out", "/bin/sh", "-c",
		`echo "error: pack 1234 contains 1 errors" >&2; exit 1`); err == nil {
		t.Fatal("the failed step ended well")
	}
	mustSh(t, l.checkResultScript(), "result", "disk", "5", "5")
	r := readCheckResult(t, l)
	if r.OK() || r.FailedStep != stepCheck || !strings.Contains(r.Error, "pack 1234") {
		t.Errorf("result %+v", r)
	}
}

func TestCheckResultsOfAnotherFormatOrWithUnknownLinesAreRefused(t *testing.T) {
	good := "format=1\ntarget=disk\nstarted=\nfinished=1700000000\nservice_result=success\nexit_status=\nfailed_step=\n" +
		"data_percent=5\nfiles_wanted=5\nfiles_chosen=\nfiles_restored=\nerror=\n"
	r, err := ParseCheckResult([]byte(good))
	if err != nil || !r.OK() || !r.RestoreSkipped() || r.DataPercent != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"target=disk\nfinished=1\n", "format=2\nfinished=1\n", ""} {
		if _, err := ParseCheckResult([]byte(bad)); !formatnum.Is(err) {
			t.Errorf("%q: %v, want a format error", bad, err)
		}
	}
	for _, bad := range []string{good + "more=1\n", good + "target=other\n", "format=1\ntarget=disk\n", good + "junk\n",
		strings.Replace(good, "files_chosen=", "files_chosen=-1", 1), strings.Replace(good, "finished=1700000000", "finished=soon", 1)} {
		if _, err := ParseCheckResult([]byte(bad)); err == nil || formatnum.Is(err) {
			t.Errorf("%q: %v, want a refusal", bad, err)
		}
	}
}

func TestCheckServiceHasATurnOfItsOwnReadsDataAndRestoresIntoItsOwnFolder(t *testing.T) {
	s := NewSettings()
	s.Target = "disk"
	s.CheckPercent, s.CheckFiles = 12, 7
	unit, err := CheckService(s, target(t, "local", "path=/srv/backup"))
	if err != nil {
		t.Fatal(err)
	}
	got := lines(unit)
	for _, want := range []string{
		"Wants=" + CheckHeavyTurn, "After=" + CheckHeavyTurn, "Type=oneshot", "ConditionPathExists=" + ResultPath,
		"CacheDirectory=qhost-backup-check", "StateDirectory=qhost-backup-check", "ProtectSystem=strict", "ProtectHome=yes",
		"LoadCredentialEncrypted=qhost-backup-disk.key:/etc/credstore.encrypted/qhost-backup-disk.key",
		"RestrictAddressFamilies=AF_UNIX", "IPAddressDeny=any",
		"CapabilityBoundingSet=CAP_CHOWN CAP_FOWNER CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_SETFCAP",
	} {
		if !got[want] {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if CheckHeavyTurn == HeavyTurn {
		t.Error("the check takes the turn of the backup, so both could run together")
	}
	for _, want := range []string{
		" check '--read-data-subset=12%%'\n", " 7 ", " --no-lock ",
		"--password-file /run/credentials/" + CheckServiceUnit + "/qhost-backup-disk.key",
		` snapshots --json --tag qhost --host "$$h" --latest 1`,
		" result disk 12 7\n",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	for _, never := range []string{"ReadWritePaths", "RestrictSUIDSGID", "PrivateNetwork", "ProtectHome=read-only", "ExecStart=-"} {
		if strings.Contains(unit, never) {
			t.Errorf("the unit holds %q:\n%s", never, unit)
		}
	}
	if _, err := CheckService(NewSettings(), target(t, "local", "path=/srv/backup")); err == nil {
		t.Error("a unit without a target was written")
	}
}

func TestCheckServiceReachesTheTargetLikeTheBackupDoes(t *testing.T) {
	s := NewSettings()
	s.Target = "far"
	unit, err := CheckService(s, target(t, "s3", "endpoint=https://s3.example.org", "bucket=demo-bucket"))
	if err != nil {
		t.Fatal(err)
	}
	got := lines(unit)
	for _, want := range []string{"IPAddressDeny=link-local multicast", "Wants=network-online.target",
		"Environment=AWS_SHARED_CREDENTIALS_FILE=/run/credentials/" + CheckServiceUnit + "/qhost-backup-far.access",
		"LoadCredentialEncrypted=qhost-backup-far.access:/etc/credstore.encrypted/qhost-backup-far.access"} {
		if !got[want] {
			t.Errorf("the unit lacks %q", want)
		}
	}
}

func TestCheckTimerRunsOnceAWeekAndCatchesUpAMissedRun(t *testing.T) {
	got := lines(CheckTimer())
	for _, want := range []string{"OnCalendar=Sun *-*-* 04:00:00", "Persistent=true", "WantedBy=timers.target"} {
		if !got[want] {
			t.Errorf("the timer lacks %q", want)
		}
	}
}

func TestTheShareAndTheNumberOfFilesOfTheCheckAreSettings(t *testing.T) {
	s := NewSettings()
	if s.CheckData() != DefaultCheckPercent || s.CheckFileCount() != DefaultCheckFiles {
		t.Errorf("defaults %d %d", s.CheckData(), s.CheckFileCount())
	}
	keep := []string{"keep-daily=7", "keep-weekly=4", "keep-monthly=12"}
	got, err := s.ApplyArgs(append([]string{"check-percent=20", "check-files=3"}, keep...))
	if err != nil || got.CheckData() != 20 || got.CheckFileCount() != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	again, err := got.ApplyArgs(keep)
	if err != nil || again.CheckPercent != 20 || again.CheckFiles != 3 {
		t.Errorf("a change of the retention lost the choices of the check: %+v %v", again, err)
	}
	if back, err := NewSettings().ApplyArgs(got.Args()); err != nil || back.CheckPercent != 20 || back.CheckFiles != 3 {
		t.Errorf("the choices do not round trip: %+v %v", back, err)
	}
	for _, bad := range []string{"check-percent=101", "check-percent=-1", "check-files=101", "check-files=x"} {
		if _, err := s.ApplyArgs(append([]string{bad}, keep...)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
