package hostchange

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// backupWorld stands in for systemd-creds, restic and rm: encrypt writes a stand-in file that never holds the
// secret, decrypt prints the stand-in key, rm removes the files, and the list step runs for real in a temporary tree.
type backupWorld struct {
	credDir    string
	calls      []string
	stdins     map[string]string
	failRestic bool
	plainKey   string
}

func (w *backupWorld) Run(_ context.Context, c Command) ([]byte, error) {
	w.calls = append(w.calls, c.Display())
	w.stdins[c.Display()] = string(c.Secret)
	switch {
	case c.Builtin && c.Argv[0] == stepBackupKeys:
		return nil, runBackupKeysStep(context.Background(), c, w.decrypt, systemFileOps)
	case c.Builtin:
		return nil, runBackupTargetStep(c, systemFileOps)
	case c.Argv[0] == "systemd-creds" && c.Argv[1] == "encrypt":
		return nil, os.WriteFile(filepath.Join(w.credDir, filepath.Base(c.Argv[4])), []byte("encrypted stand-in"), 0o600)
	case c.Argv[0] == "systemd-creds" && c.Argv[1] == "decrypt":
		return []byte(w.plainKey), nil
	case c.Argv[0] == "rm":
		for _, p := range c.Argv[2:] {
			if err := os.Remove(filepath.Join(w.credDir, filepath.Base(p))); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
	case c.Argv[0] == "systemd-run" && w.failRestic:
		return []byte("Fatal: create repository failed"), errors.New("exit status 1")
	}
	return nil, nil
}

// decrypt returns the key that encrypt received for the target.
func (w *backupWorld) decrypt(_ context.Context, target string) (string, error) {
	cred := backuptarget.KeyCredential(target)
	if _, err := os.Stat(filepath.Join(w.credDir, cred)); err != nil {
		return "", err
	}
	return w.stdins[Command{Argv: backuptarget.EncryptArgv(cred), Secret: []byte("x"), SecretLabel: backupKeyLabel}.Display()], nil
}

type backupFixture struct {
	w       *backupWorld
	runner  *Runner
	dir     string
	audited []AuditEntry
}

func newBackupFixture(t *testing.T) *backupFixture {
	t.Helper()
	dir := t.TempDir()
	f := &backupFixture{dir: dir, w: &backupWorld{credDir: filepath.Join(dir, "credstore"), stdins: map[string]string{}}}
	for _, d := range []string{"credstore", "qhost-etc"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// The folder of the list is root:qhost 0750 on a host; a new list takes its group and 0640 from it.
	if err := os.Chmod(filepath.Join(dir, "qhost-etc"), 0o750); err != nil {
		t.Fatal(err)
	}
	oldList, oldCred := backupTargetsPath, backupCredentialDir
	backupTargetsPath, backupCredentialDir = filepath.Join(dir, "qhost-etc", "backup.json"), f.w.credDir
	t.Cleanup(func() { backupTargetsPath, backupCredentialDir = oldList, oldCred })
	j, err := OpenJournal(filepath.Join(dir, "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	f.runner = &Runner{Registry: Default(), Journal: j, Exec: f.w, SudoUID: 1000,
		Now:    func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		Record: func(a AuditEntry) error { f.audited = append(f.audited, a); return nil }}
	return f
}

// backupInput is the input of backup.add-target with a key made at run time; confirm "" types back its last group.
func backupInput(t *testing.T, confirm string, access backuptarget.Access) (string, []byte) {
	t.Helper()
	key, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if confirm == "" {
		confirm = backuptarget.ConfirmPart(key)
	}
	in, err := json.Marshal(backuptarget.Input{Key: key, Confirm: confirm, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	return key, in
}

func invented(t *testing.T) string {
	t.Helper()
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

// everything is the content of every file below the fixture, the stand-in credentials excepted, with the audit entries.
func (f *backupFixture) everything(t *testing.T) string {
	t.Helper()
	var all bytes.Buffer
	err := filepath.WalkDir(f.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		all.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	audit, _ := json.Marshal(f.audited)
	return all.String() + string(audit)
}

// noSecretAnywhere fails when a secret is part of a command line, a file below the fixture or the action log.
func (f *backupFixture) noSecretAnywhere(t *testing.T, secrets ...string) {
	t.Helper()
	all := f.everything(t) + strings.Join(f.w.calls, "\n")
	for _, s := range secrets {
		if strings.Contains(all, s) {
			t.Fatal("a secret is part of a command, on disk or in the action log")
		}
	}
}

var sftpArgs = []string{"box", "sftp", "host=backup.example.org", "port=23", "user=u100", "auth=password", "path=backups"}

func TestBackupAddEncryptsTheSecretsAndListsTheTargetWithoutThem(t *testing.T) {
	f := newBackupFixture(t)
	password := invented(t)
	key, in := backupInput(t, "", backuptarget.Access{Password: password})
	res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, sftpArgs, in)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%+v %v", res, err)
	}
	encryptKey := "systemd-creds encrypt --name=qhost-backup-box.key - /etc/credstore.encrypted/qhost-backup-box.key < <key of the backups>"
	encryptAccess := "systemd-creds encrypt --name=qhost-backup-box.access - /etc/credstore.encrypted/qhost-backup-box.access < <access to the target>"
	want := []string{
		"mkdir -p -m 0700 /etc/credstore.encrypted", encryptKey, encryptAccess,
		shellLine(backuptarget.UnitArgv("box", mustTarget(t, sftpArgs), "init", backuptarget.Repo.Init)),
		"[builtin] backup-target set box sftp auth=password host=backup.example.org path=backups port=23 user=u100",
	}
	sameList(t, "executed", f.w.calls, want)
	sameList(t, "journaled", res.Entry.Commands, want)
	if f.w.stdins[encryptKey] != key || f.w.stdins[encryptAccess] != password+"\n" {
		t.Errorf("standard inputs %q", f.w.stdins)
	}
	f.noSecretAnywhere(t, key, password)
	st, err := backuptarget.Read(backupTargetsPath)
	if err != nil || st.Targets["box"] != mustTarget(t, sftpArgs) {
		t.Fatalf("%+v %v", st, err)
	}
	info, err := os.Stat(backupTargetsPath)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("the list has %v, want 0640: %v", info.Mode(), err)
	}
	data, _ := os.ReadFile(backupTargetsPath)
	if !strings.Contains(string(data), `"format": 1`) {
		t.Errorf("no format number: %s", data)
	}
}

func TestBackupAddWithoutConfirmationSetsUpNothing(t *testing.T) {
	f := newBackupFixture(t)
	for _, confirm := range []string{"zzzz", "-"} {
		_, in := backupInput(t, confirm, backuptarget.Access{Password: invented(t)})
		_, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, sftpArgs, in)
		var arg *ArgumentError
		if !errors.As(err, &arg) || !strings.Contains(err.Error(), "not confirmed") {
			t.Fatalf("confirm %q: %v", confirm, err)
		}
	}
	if len(f.w.calls) != 0 {
		t.Fatalf("ran %v", f.w.calls)
	}
	if _, err := os.Stat(backupTargetsPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the list exists: %v", err)
	}
}

func TestBackupAddTakesEverythingBackWhenResticFails(t *testing.T) {
	f := newBackupFixture(t)
	f.w.failRestic = true
	_, in := backupInput(t, "", backuptarget.Access{Password: invented(t)})
	res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, sftpArgs, in)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%+v %v", res, err)
	}
	if entries, _ := os.ReadDir(f.w.credDir); len(entries) != 0 {
		t.Errorf("credentials left: %v", entries)
	}
	if st, err := backuptarget.Read(backupTargetsPath); err != nil || len(st.Targets) != 0 {
		t.Errorf("list %+v %v", st, err)
	}
}

func TestBackupAddRefusesATakenNameOrAnExistingCredential(t *testing.T) {
	f := newBackupFixture(t)
	if err := os.WriteFile(filepath.Join(f.w.credDir, "qhost-backup-box.key"), []byte("older"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, in := backupInput(t, "", backuptarget.Access{Password: invented(t)})
	var refused *RefusedError
	if _, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, sftpArgs, in); !errors.As(err, &refused) {
		t.Fatalf("an existing credential: %v", err)
	}
	local := []string{"disk", "local", "path=/srv/backup"}
	_, in = backupInput(t, "", backuptarget.Access{})
	if res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, local, in); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, local, in); !errors.As(err, &refused) {
		t.Fatalf("a taken name: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.w.credDir, "qhost-backup-box.key")); string(b) != "older" {
		t.Fatal("an existing credential was overwritten")
	}
}

func TestBackupShowKeyWritesTheKeyToTheOutputOnly(t *testing.T) {
	f := newBackupFixture(t)
	key, in := backupInput(t, "", backuptarget.Access{})
	f.w.plainKey = key
	if _, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{"disk", "local", "path=/srv/backup"}, in); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	f.runner.Live = &out
	res, err := f.runner.Apply(context.Background(), ActionBackupShowKey, []string{"disk"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible {
		t.Fatalf("%+v %v", res, err)
	}
	sameList(t, "journaled", res.Entry.Commands, []string{
		"systemd-creds decrypt --name=qhost-backup-disk.key /etc/credstore.encrypted/qhost-backup-disk.key -"})
	if out.String() != key {
		t.Fatalf("output %q", out.String())
	}
	if strings.Contains(f.everything(t), key) {
		t.Fatal("the key is on disk or in the action log")
	}
	var refused *RefusedError
	if _, err := f.runner.Apply(context.Background(), ActionBackupShowKey, []string{"other"}, nil); !errors.As(err, &refused) {
		t.Fatalf("an unknown target: %v", err)
	}
}

func TestBackupCheckAndRemoveBuildTheirCommandsFromTheList(t *testing.T) {
	f := newBackupFixture(t)
	s3 := []string{"cloud", "s3", "endpoint=https://s3.example.com", "bucket=demo-backups"}
	_, in := backupInput(t, "", backuptarget.Access{KeyID: invented(t), SecretKey: invented(t)})
	if res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, s3, in); err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	plan, err := f.runner.Registry.Describe(ActionBackupCheckTarget, []string{"cloud"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "check", displays(plan.Commands), []string{shellLine(backuptarget.UnitArgv("cloud", mustTarget(t, s3), "check", backuptarget.Repo.Open))})
	if !plan.Live || plan.NotReversible == "" {
		t.Errorf("%+v", plan)
	}
	if _, err := f.runner.Registry.Describe(ActionBackupCheckTarget, []string{"other"}, nil); err == nil {
		t.Error("a check of an unknown target was planned")
	}

	f.useServices(nil)
	f.w.calls = nil
	res, err := f.runner.Apply(context.Background(), ActionBackupRemoveTarget, []string{"cloud"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Reversible || res.Entry.Check != CheckPassed {
		t.Fatalf("%+v %v", res, err)
	}
	sameList(t, "remove", f.w.calls, []string{
		"rm -f /etc/credstore.encrypted/qhost-backup-cloud.key /etc/credstore.encrypted/qhost-backup-cloud.access",
		"[builtin] backup-target delete cloud", "[builtin] backup-keys delete cloud"})
	if !strings.Contains(res.Entry.Sentence, "repository at the target stays") {
		t.Errorf("sentence %q", res.Entry.Sentence)
	}
}

func TestBackupUndoOfAddRemovesTheTarget(t *testing.T) {
	f := newBackupFixture(t)
	_, in := backupInput(t, "", backuptarget.Access{})
	res, err := f.runner.Apply(context.Background(), ActionBackupAddTarget, []string{"disk", "local", "path=/srv/backup"}, in)
	if err != nil {
		t.Fatal(err)
	}
	undo, err := f.runner.Undo(context.Background(), res.Entry.ID)
	if err != nil || undo.Entry.Result != ResultApplied || undo.Entry.Check != CheckPassed {
		t.Fatalf("%+v %v", undo, err)
	}
}

func TestBackupPlansCanBePreviewedForEveryKind(t *testing.T) {
	r := Default()
	for _, args := range [][]string{
		{"disk", "local", "path=/srv/backup"}, sftpArgs,
		{"key", "sftp", "host=backup.example.org", "user=u100", "auth=key", "path=b"},
		{"cloud", "s3", "endpoint=https://s3.example.com", "bucket=demo-backups"},
		{"rest", "rest", "url=https://rest.example.net/", "user=demo"},
	} {
		if _, err := r.Preview(ActionBackupAddTarget, args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, id := range []string{ActionBackupShowKey, ActionBackupRemoveTarget} {
		if _, err := r.Preview(id, []string{"../x"}); err == nil {
			t.Errorf("%s took a bad name", id)
		}
	}
}

func mustTarget(t *testing.T, args []string) backuptarget.Target {
	t.Helper()
	tg, err := backuptarget.ParseArgs(args[1], args[2:])
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func shellLine(argv []string) string { return Command{Argv: argv}.Display() }
