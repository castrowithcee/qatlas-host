package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// adoptWorld stands in for systemd-creds, restic, systemctl and rm below a temporary root. The repository opens only
// with repoKey, which encrypt received last; systemctl keeps which units are enabled.
type adoptWorld struct {
	root, credDir string
	repoKey       string
	lastKey       string
	enabled       map[string]bool
	calls         []string
}

func (w *adoptWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	switch {
	case c.Builtin:
		return nil, w.builtin(c)
	case c.Argv[0] == "systemd-creds":
		if strings.HasSuffix(c.Argv[2], ".key") {
			w.lastKey = string(c.Secret)
		}
		return nil, os.WriteFile(filepath.Join(w.credDir, filepath.Base(c.Argv[4])), []byte("encrypted stand-in"), 0o600)
	case c.Argv[0] == "systemd-run" && w.lastKey != w.repoKey:
		return []byte("Fatal: wrong password or no key found"), errors.New("exit status 1")
	case c.Argv[0] == "systemctl" && (c.Argv[1] == "enable" || c.Argv[1] == "disable"):
		for _, u := range c.Argv[slices.Index(c.Argv, "--")+1:] {
			w.enabled[u] = c.Argv[1] == "enable"
		}
	case c.Argv[0] == "rm":
		return nil, w.remove(c.Argv[2:])
	}
	return nil, nil
}

func (w *adoptWorld) builtin(c Command) error {
	switch c.Argv[0] {
	case stepBackupCron:
		return runBackupCronStep(c, w.root)
	case stepBackupTarget:
		return runBackupTargetStep(c, systemFileOps)
	case stepBackupKeys:
		decrypt := func(context.Context, string) (string, error) { return w.lastKey, nil }
		return runBackupKeysStep(context.Background(), c, decrypt, systemFileOps)
	}
	return runFileStep(c, systemFileOps)
}

// remove removes the files below the root and the stand-ins of the credentials.
func (w *adoptWorld) remove(paths []string) error {
	for _, p := range paths {
		if p == "--" {
			continue
		}
		if strings.HasPrefix(p, backuptarget.CredentialDir) {
			p = filepath.Join(w.credDir, filepath.Base(p))
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (w *adoptWorld) systemctl(_ context.Context, _ string, args ...string) ([]byte, error) {
	switch args[0] {
	case "is-enabled":
		if !w.enabled[args[len(args)-1]] {
			return nil, errors.New("exit status 1")
		}
	case "show":
		data, _ := os.ReadFile(filepath.Join(w.root, backuprun.TimerPath))
		for _, l := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(l, "OnCalendar="); ok {
				return []byte("TimersCalendar={ OnCalendar=" + v + " ; next_elapse=n/a }\n"), nil
			}
		}
	}
	return nil, nil
}

type adoptFixture struct {
	w      *adoptWorld
	host   BackupHost
	runner *Runner
}

// cronFile is a backup with restic that cron starts, in a file with a line that is no backup.
const cronFile = "SHELL=/bin/sh\n# nightly backup\n15 3 * * * root restic -r /srv/restic-repo backup /etc\n0 4 * * * root /usr/local/bin/cleanup\n"

func newAdoptFixture(t *testing.T) *adoptFixture {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"etc/systemd/system", "etc/qhost", "etc/cron.d", "credstore"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "etc/os-release"), []byte("ID=debian\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &adoptWorld{root: root, credDir: filepath.Join(root, "credstore"), repoKey: invented(t), enabled: map[string]bool{}}
	oldList, oldCred := backupTargetsPath, backupCredentialDir
	backupTargetsPath, backupCredentialDir = filepath.Join(root, backuptarget.FilePath), w.credDir
	t.Cleanup(func() { backupTargetsPath, backupCredentialDir = oldList, oldCred })
	f := &adoptFixture{w: w, host: BackupHost{Root: root, Env: pkgmgr.Env{FS: os.DirFS(root), Run: w.systemctl}}}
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

func (f *adoptFixture) write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(f.host.path(p), []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func (f *adoptFixture) read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(f.host.path(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// finding is the only backup the fixture holds.
func (f *adoptFixture) finding(t *testing.T) backupforeign.Finding {
	t.Helper()
	res := backupforeign.Detect(f.w.root)
	if len(res.Findings) != 1 {
		t.Fatalf("findings %+v", res.Findings)
	}
	return res.Findings[0]
}

func (f *adoptFixture) adopt(t *testing.T, fd backupforeign.Finding, key string) (Result, error) {
	t.Helper()
	in, err := json.Marshal(backuptarget.Input{Key: key})
	if err != nil {
		t.Fatal(err)
	}
	args := BackupAdoptArgs(fd, "old", []string{"mon"}, 90, "UTC", backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/restic-repo"})
	return f.runner.Apply(context.Background(), ActionBackupAdopt, args, in)
}

// unchanged fails unless the fixture holds no target, no credential and no unit of qhost.
func (f *adoptFixture) unchanged(t *testing.T) {
	t.Helper()
	if st, err := readBackupTargets(); err != nil || len(st.Targets) != 0 {
		t.Errorf("targets %+v %v", st.Targets, err)
	}
	if left, _ := os.ReadDir(f.w.credDir); len(left) != 0 {
		t.Errorf("credentials are left: %v", left)
	}
	for _, u := range adoptUnits {
		if _, err := os.Stat(f.host.path(u.path)); !os.IsNotExist(err) {
			t.Errorf("%s is there: %v", u.path, err)
		}
	}
}

// noKey fails when the key is part of a command line, the journal or any file below the root.
func (f *adoptFixture) noKey(t *testing.T, key string) {
	t.Helper()
	all := strings.Join(f.w.calls, "\n")
	_ = filepath.WalkDir(f.w.root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(p)
			all += string(data)
		}
		return nil
	})
	if strings.Contains(all, key) {
		t.Fatal("the key is part of a command, the journal or a file")
	}
}

func TestBackupAdoptSwitchesOffTheCronLineAndUndoGivesItBack(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/cron.d/restic", cronFile)
	fd := f.finding(t)
	res, err := f.adopt(t, fd, f.w.repoKey)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	want := strings.Replace(cronFile, "15 3", cronMark(fd.ID)+"15 3", 1)
	if got := f.read(t, "/etc/cron.d/restic"); got != want {
		t.Errorf("cron file:\n%s", got)
	}
	if info, _ := os.Stat(f.host.path("/etc/cron.d/restic")); info.Mode().Perm() != 0o640 {
		t.Errorf("the mode changed to %v", info.Mode())
	}
	if found := backupforeign.Detect(f.w.root).Findings; len(found) != 0 {
		t.Errorf("the old backup is still found: %+v", found)
	}
	if s, ok, err := backuprun.ReadSettings(f.host.path(backuprun.SettingsPath)); !ok || err != nil || s.Target != "old" {
		t.Errorf("settings %+v %v %v", s, ok, err)
	}
	if !strings.Contains(strings.Join(f.w.calls, "\n"), "restic --no-cache --password-file /run/credentials/qhost-backup-old-adopt.service/qhost-backup-old.key --repo /srv/restic-repo cat config") {
		t.Errorf("the key is not checked against the repository:\n%s", strings.Join(f.w.calls, "\n"))
	}
	f.noKey(t, f.w.repoKey)
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, "/etc/cron.d/restic"); got != cronFile {
		t.Errorf("the cron file is not back:\n%s", got)
	}
	f.unchanged(t)
}

func TestBackupAdoptDisablesTheTimerAndUndoEnablesIt(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/systemd/system/nightly.timer", "[Timer]\nOnCalendar=daily\n")
	f.write(t, "/etc/systemd/system/nightly.service", "[Service]\nExecStart=/usr/bin/restic -r /srv/restic-repo backup /etc\n")
	f.w.enabled["nightly.timer"] = true
	res, err := f.adopt(t, f.finding(t), f.w.repoKey)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if f.w.enabled["nightly.timer"] || !f.w.enabled[backuprun.TimerUnit] {
		t.Errorf("enabled %v", f.w.enabled)
	}
	if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !f.w.enabled["nightly.timer"] || f.w.enabled[backuprun.TimerUnit] || f.w.enabled[backuprun.CheckTimerUnit] {
		t.Errorf("enabled after undo %v", f.w.enabled)
	}
	if got := f.read(t, "/etc/systemd/system/nightly.service"); !strings.Contains(got, "restic") {
		t.Errorf("the old unit changed: %s", got)
	}
	f.unchanged(t)
}

func TestBackupAdoptWithAWrongKeyChangesNothing(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/cron.d/restic", cronFile)
	wrong := invented(t)
	res, err := f.adopt(t, f.finding(t), wrong)
	if err != nil || res.Entry.Result != ResultRestored || !strings.Contains(res.Entry.Error, "wrong password") {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if got := f.read(t, "/etc/cron.d/restic"); got != cronFile {
		t.Errorf("the cron file changed:\n%s", got)
	}
	f.unchanged(t)
	f.noKey(t, wrong)
}

func TestBackupAdoptRefusesWithoutAKey(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/cron.d/restic", cronFile)
	for _, key := range []string{"", "short", " " + invented(t)} {
		_, err := f.adopt(t, f.finding(t), key)
		var arg *ArgumentError
		if !errors.As(err, &arg) {
			t.Errorf("key %q: %v", key, err)
		}
	}
	if len(f.w.calls) != 0 {
		t.Errorf("commands ran: %v", f.w.calls)
	}
}

func TestBackupAdoptRefusesAnotherToolAndAChangedLine(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/cron.d/restic", cronFile)
	fd := f.finding(t)
	in, _ := json.Marshal(backuptarget.Input{Key: f.w.repoKey})
	args := append(BackupAdoptArgs(fd, "old", []string{"mon"}, 90, "UTC", backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/b"}), "tool=borg")
	if _, err := f.runner.Apply(context.Background(), ActionBackupAdopt, args, in); err == nil || !strings.Contains(err.Error(), "tool restic") {
		t.Errorf("a borg target for restic: %v", err)
	}
	changed := strings.Replace(cronFile, "15 3", "20 3", 1)
	f.write(t, "/etc/cron.d/restic", changed)
	var refused *RefusedError
	if _, err := f.adopt(t, fd, f.w.repoKey); !errors.As(err, &refused) {
		t.Errorf("changed line: %v", err)
	}
	if got := f.read(t, "/etc/cron.d/restic"); got != changed || len(f.w.calls) != 0 {
		t.Errorf("something changed: %v\n%s", f.w.calls, got)
	}
	f.unchanged(t)
}

func TestBackupCronStepChangesOnlyTheLineOfTheFinding(t *testing.T) {
	f := newAdoptFixture(t)
	f.write(t, "/etc/cron.d/restic", cronFile)
	fd := f.finding(t)
	step := func(verb, id string) error {
		return runBackupCronStep(Command{Argv: []string{stepBackupCron, verb, "/etc/cron.d/restic", id}, Builtin: true}, f.w.root)
	}
	if err := step(cronOff, "0123456789ab"); err == nil || f.read(t, "/etc/cron.d/restic") != cronFile {
		t.Errorf("an unknown id changed the file: %v", err)
	}
	if err := step(cronOn, fd.ID); err == nil || f.read(t, "/etc/cron.d/restic") != cronFile {
		t.Errorf("on without the mark changed the file: %v", err)
	}
	if err := os.Rename(f.host.path("/etc/cron.d/restic"), f.host.path("/etc/cron.d/real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", f.host.path("/etc/cron.d/restic")); err != nil {
		t.Fatal(err)
	}
	if err := step(cronOff, fd.ID); err == nil || f.read(t, "/etc/cron.d/real") != cronFile {
		t.Errorf("a link was followed: %v", err)
	}
	if err := step(cronOff, "../../etc"); err == nil {
		t.Error("a bad id was taken")
	}
	if !bytes.Equal([]byte(f.read(t, "/etc/cron.d/real")), []byte(cronFile)) {
		t.Error("the file changed")
	}
}
