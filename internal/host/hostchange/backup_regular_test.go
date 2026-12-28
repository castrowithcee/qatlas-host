package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// regularWorld stands in for systemctl and rm below a temporary root: the file steps run for real, systemctl show
// reports the OnCalendar of the timer file and rm removes the files.
type regularWorld struct {
	root  string
	calls []string
}

func (w *regularWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch {
	case c.Builtin:
		return nil, runFileStep(c, systemFileOps)
	case c.Argv[0] == "rm":
		for _, p := range c.Argv[3:] {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
	}
	return nil, nil
}

func (w *regularWorld) systemctl(_ context.Context, name string, args ...string) ([]byte, error) {
	w.calls = append(w.calls, name+" "+strings.Join(args, " "))
	if args[0] != "show" {
		return nil, nil
	}
	data, _ := os.ReadFile(filepath.Join(w.root, backuprun.TimerPath))
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(l, "OnCalendar="); ok {
			return []byte("TimersCalendar={ OnCalendar=" + v + " ; next_elapse=n/a }\n"), nil
		}
	}
	return []byte("TimersCalendar=\n"), nil
}

type regularFixture struct {
	w      *regularWorld
	host   BackupHost
	runner *Runner
}

// newRegularFixture is a Debian host with the folders of the units and of the settings and the target disk.
func newRegularFixture(t *testing.T) *regularFixture {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"etc/systemd/system", "etc/qhost"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "etc/os-release"), []byte("ID=debian\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := backupTargetsPath
	backupTargetsPath = filepath.Join(root, backuptarget.FilePath)
	t.Cleanup(func() { backupTargetsPath = old })
	disk := backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/backup"}
	data, err := backuptarget.NewState().With("disk", &disk).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupTargetsPath, data, 0o640); err != nil {
		t.Fatal(err)
	}
	w := &regularWorld{root: root}
	f := &regularFixture{w: w, host: BackupHost{Root: root, Env: pkgmgr.Env{FS: os.DirFS(root), Run: w.systemctl}}}
	r := NewRegistry()
	if err := RegisterBackupRunActions(r, f.host); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(filepath.Join(root, "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	f.runner = &Runner{Registry: r, Journal: j, Exec: w, SudoUID: 1000,
		Now:    func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		Record: func(AuditEntry) error { return nil }}
	return f
}

func (f *regularFixture) apply(t *testing.T, action string, args ...string) Result {
	t.Helper()
	res, err := f.runner.Apply(context.Background(), action, args, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%s: %+v %v", action, res.Entry, err)
	}
	return res
}

func (f *regularFixture) read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(f.host.path(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBackupEnableWritesTheUnitsAndStartsTheTimer(t *testing.T) {
	f := newRegularFixture(t)
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon", "thu"}, 90, "UTC")...)
	service := f.read(t, backuprun.ServicePath)
	for _, want := range []string{"LoadCredentialEncrypted=qhost-backup-disk.key:", "ProtectSystem=strict\n",
		"Wants=" + backuprun.HeavyTurn + "\n", " dpkg --get-selections\n", " result disk\n"} {
		if !strings.Contains(service, want) {
			t.Errorf("the service lacks %q", want)
		}
	}
	if timer := f.read(t, backuprun.TimerPath); !strings.Contains(timer, "OnCalendar=Mon,Thu *-*-* 01:30:00 UTC\n") {
		t.Errorf("timer:\n%s", timer)
	}
	if s, ok, err := backuprun.ReadSettings(f.host.path(backuprun.SettingsPath)); !ok || err != nil || s.Target != "disk" {
		t.Errorf("settings %+v %v %v", s, ok, err)
	}
	if info, err := os.Stat(f.host.path(backuprun.SettingsPath)); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the settings are not 0640 like their folder allows: %v", err)
	}
	calls := strings.Join(f.w.calls, "\n")
	for _, want := range []string{"systemctl daemon-reload", "systemctl enable -- qhost-backup.timer", "systemctl restart -- qhost-backup.timer"} {
		if !strings.Contains(calls, want) {
			t.Errorf("no %q in\n%s", want, calls)
		}
	}
	if !f.host.TimerExists() {
		t.Error("the backup does not count as switched on")
	}
}

func TestBackupEnableAlsoWritesTheWeeklyCheckAndDisableRemovesIt(t *testing.T) {
	f := newRegularFixture(t)
	res := f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	if got := f.read(t, backuprun.CheckTimerPath); got != backuprun.CheckTimer() {
		t.Errorf("check timer:\n%s", got)
	}
	check := f.read(t, backuprun.CheckServicePath)
	if !strings.Contains(check, "Wants="+backuprun.CheckHeavyTurn+"\n") || !strings.Contains(check, "--read-data-subset=5%%") {
		t.Errorf("check service:\n%s", check)
	}
	if got := strings.Join(res.Entry.Commands, "\n"); !strings.Contains(got, "systemctl enable --now -- "+backuprun.CheckTimerUnit) {
		t.Errorf("the check timer is not started: %q", got)
	}
	f.apply(t, ActionBackupSettings, "keep-daily=7", "keep-weekly=4", "keep-monthly=12", "check-percent=20", "check-files=3")
	check = f.read(t, backuprun.CheckServicePath)
	if !strings.Contains(check, "--read-data-subset=20%%") || !strings.Contains(check, " result disk 20 3\n") {
		t.Errorf("a change of the settings did not reach the check:\n%s", check)
	}
	f.apply(t, ActionBackupDisable)
	for _, p := range []string{backuprun.CheckServicePath, backuprun.CheckTimerPath} {
		if _, err := os.Stat(f.host.path(p)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
}

func TestAHostWithTheBackupButWithoutTheCheckGetsTheCheckUnits(t *testing.T) {
	f := newRegularFixture(t)
	ctx := context.Background()
	if f.host.CheckUnitsMissing() {
		t.Error("units are missing while the backup is off")
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	for _, p := range []string{backuprun.CheckServicePath, backuprun.CheckTimerPath} {
		if err := os.Remove(f.host.path(p)); err != nil {
			t.Fatal(err)
		}
	}
	if !f.host.CheckUnitsMissing() {
		t.Fatal("the missing units are not seen")
	}
	if err := f.host.AddCheckUnits(ctx); err != nil || f.host.CheckUnitsMissing() {
		t.Fatalf("add: %v", err)
	}
	if got := f.read(t, backuprun.CheckTimerPath); got != backuprun.CheckTimer() {
		t.Errorf("check timer:\n%s", got)
	}
	if err := f.host.RemoveCheckUnits(ctx); err != nil || !f.host.CheckUnitsMissing() {
		t.Fatalf("remove: %v", err)
	}
}

func TestAServiceOfAnEarlierReleaseIsRenewedToCopyTheRuntimeData(t *testing.T) {
	f := newRegularFixture(t)
	ctx := context.Background()
	if missing, err := f.host.RuntimeCopyMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v while the backup is off", missing, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	want := f.read(t, backuprun.ServicePath)
	if missing, err := f.host.RuntimeCopyMissing(); missing || err != nil {
		t.Fatalf("missing = %v, %v for a new service", missing, err)
	}
	const old = "[Service]\nExecStart=/bin/true\n"
	if err := os.WriteFile(f.host.path(backuprun.ServicePath), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if missing, err := f.host.RuntimeCopyMissing(); !missing || err != nil {
		t.Fatalf("missing = %v, %v for an old service", missing, err)
	}
	undo, err := f.host.RenewService(ctx)
	if err != nil || f.read(t, backuprun.ServicePath) != want {
		t.Fatalf("renew: %v\n%s", err, f.read(t, backuprun.ServicePath))
	}
	if err := undo(ctx); err != nil || f.read(t, backuprun.ServicePath) != old {
		t.Fatalf("undo: %v", err)
	}
}

func TestBackupEnableRefusesATargetThatIsNotListed(t *testing.T) {
	f := newRegularFixture(t)
	_, err := f.runner.Apply(context.Background(), ActionBackupEnable, BackupEnableArgs("other", []string{"mon"}, 60, "local"), nil)
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "no backup target") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(f.host.path(backuprun.ServicePath)); !os.IsNotExist(err) {
		t.Errorf("a unit was written: %v", err)
	}
	for _, args := range [][]string{{"disk"}, {"Disk", "mon", "01:00", "local"}, {"disk", "mon", "1:00", "local"}, {"disk", "funday", "01:00", "local"}} {
		if _, err := f.runner.Registry.Describe(ActionBackupEnable, args, nil); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}

func TestBackupSettingsChangeTheRunningServiceOnlyWhileItIsOn(t *testing.T) {
	f := newRegularFixture(t)
	settings := []string{"include=/data", "exclude=/home/*/Videos", "keep-daily=3", "keep-weekly=2", "keep-monthly=1"}
	res := f.apply(t, ActionBackupSettings, settings...)
	if _, err := os.Stat(f.host.path(backuprun.ServicePath)); !os.IsNotExist(err) || len(res.Entry.Commands) != 1 {
		t.Errorf("the switched-off backup got a service: %v %q", err, res.Entry.Commands)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "local")...)
	service := f.read(t, backuprun.ServicePath)
	if !strings.Contains(service, " /data /var/cache/qhost-backup/host\n") || !strings.Contains(service, "--keep-daily 3 --keep-weekly 2 --keep-monthly 1 ") {
		t.Errorf("enable lost the settings:\n%s", service)
	}
	f.apply(t, ActionBackupSettings, "keep-daily=7", "keep-weekly=4", "keep-monthly=12")
	service = f.read(t, backuprun.ServicePath)
	if strings.Contains(service, "/data") || strings.Contains(service, "Videos") || !strings.Contains(service, "--keep-daily 7 ") {
		t.Errorf("the service keeps the old settings:\n%s", service)
	}
	if s, _, _ := backuprun.ReadSettings(f.host.path(backuprun.SettingsPath)); s.Target != "disk" {
		t.Errorf("the settings lost the target: %+v", s)
	}
	for _, bad := range []string{"include=/srv/a\nExecStartPre=/bin/sh", "include=/srv/%H", "include=srv"} {
		var argErr *ArgumentError
		if _, err := f.runner.Registry.Describe(ActionBackupSettings, []string{bad, "keep-daily=1", "keep-weekly=1", "keep-monthly=1"}, nil); !errors.As(err, &argErr) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestBackupDisableRemovesTheUnitsAndRunNeedsThemOn(t *testing.T) {
	f := newRegularFixture(t)
	var refused *RefusedError
	for _, action := range []string{ActionBackupDisable, ActionBackupRun} {
		if _, err := f.runner.Apply(context.Background(), action, nil, nil); !errors.As(err, &refused) {
			t.Errorf("%s while off: %v", action, err)
		}
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "local")...)
	res := f.apply(t, ActionBackupRun)
	if got := strings.Join(res.Entry.Commands, "\n"); got != "systemctl start --no-block -- qhost-backup.service" {
		t.Errorf("run: %q", got)
	}
	f.apply(t, ActionBackupDisable)
	for _, p := range []string{backuprun.ServicePath, backuprun.TimerPath} {
		if _, err := os.Stat(f.host.path(p)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	if _, ok, _ := backuprun.ReadSettings(f.host.path(backuprun.SettingsPath)); !ok {
		t.Error("the settings went with the units")
	}
	if !strings.Contains(strings.Join(f.w.calls, "\n"), "systemctl disable --now -- qhost-backup.timer") {
		t.Errorf("the timer was not stopped: %q", f.w.calls)
	}
}

func TestBackupRescheduleMovesOnlyATimerThatIsThere(t *testing.T) {
	f := newRegularFixture(t)
	if set, err := f.host.Reschedule(context.Background(), []string{"tue"}, 120, "UTC"); set || err != nil {
		t.Fatalf("without the backup: %v %v", set, err)
	}
	f.apply(t, ActionBackupEnable, BackupEnableArgs("disk", []string{"mon"}, 60, "UTC")...)
	f.w.calls = nil
	if set, err := f.host.Reschedule(context.Background(), []string{"tue", "sat"}, 125, "UTC"); !set || err != nil {
		t.Fatalf("reschedule: %v %v", set, err)
	}
	if timer := f.read(t, backuprun.TimerPath); timer != backuprun.Timer("Tue,Sat *-*-* 02:05:00 UTC") {
		t.Errorf("timer:\n%s", timer)
	}
	want := []string{"systemctl daemon-reload", "systemctl reset-failed -- qhost-backup.timer", "systemctl restart -- qhost-backup.timer"}
	if len(f.w.calls) < 3 || !slices.Equal(f.w.calls[:3], want) {
		t.Errorf("calls %q", f.w.calls)
	}
}

func TestBackupEnableSentenceNamesBothStepsBeforeTheBackup(t *testing.T) {
	plan, err := BackupHost{}.planEnable(BackupEnableArgs("disk", []string{"mon"}, 90, "UTC"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{strings.Join(backuprun.DumpsCommand, " "), "/usr/local/bin/qhost backup describe", "description of the host"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence lacks %q: %s", want, plan.Sentence)
		}
	}
}
