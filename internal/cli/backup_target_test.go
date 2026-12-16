package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// backupExec stands in for the host: it records the commands, and the stand-in decrypt prints the key.
type backupExec struct {
	calls []string
	key   string
	// snapshots is what the stand-in of the tool prints as the list of the snapshots.
	snapshots string
}

func (e *backupExec) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	e.calls = append(e.calls, c.Display())
	if c.Argv[0] == "demo-decrypt" {
		return []byte(e.key + "\n"), nil
	}
	if c.Argv[0] == "demo-snapshots" {
		return []byte(e.snapshots + "\n"), nil
	}
	return nil, nil
}

type backupCLIFixture struct {
	exec  *backupExec
	input []byte
	args  []string
	key   string
}

// setUp is the plan of a stand-in that sets a target up with the program and keeps its arguments and input.
func (f *backupCLIFixture) setUp(program string) func([]string, []byte) (hostchange.Plan, error) {
	return func(args []string, secret []byte) (hostchange.Plan, error) {
		if secret != nil && string(secret) != hostchange.DefaultPreviewSecret {
			f.input = secret
		}
		f.args = args
		return hostchange.Plan{Sentence: "Set up " + args[0] + ".", NotReversible: "demo",
			Commands: []hostchange.Command{{Argv: []string{program, args[0]}}}}, nil
	}
}

func inventedSecret(t *testing.T) string {
	t.Helper()
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

// newBackupCLIFixture runs as root with stand-ins of the backup actions that keep the input they get, a journal in a
// temporary folder, a key made at run time and a terminal that answers what answer makes of the key and types password
// where input is hidden.
func newBackupCLIFixture(t *testing.T, answer func(key string) string, password string) *backupCLIFixture {
	t.Helper()
	useHostFixture(t, 0)
	key, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	f := &backupCLIFixture{exec: &backupExec{key: key}, key: key}
	reg := hostchange.NewRegistry()
	for _, d := range []hostchange.Definition{
		{ID: hostchange.ActionBackupAddTarget, WantsSecret: true, Plan: f.setUp("demo-init")},
		{ID: hostchange.ActionBackupAttachTarget, WantsSecret: true, Plan: f.setUp("demo-open")},
		{ID: hostchange.ActionBackupListSnapshots, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "List.", NotReversible: "demo", Live: true,
				Commands: []hostchange.Command{{Argv: []string{"demo-snapshots", args[0]}}}}, nil
		}},
		{ID: hostchange.ActionBackupShowKey, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Show the key.", NotReversible: "demo", Live: true,
				Commands: []hostchange.Command{{Argv: []string{"demo-decrypt", args[0]}}}}, nil
		}},
	} {
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	old, oldIn, oldTerm, oldHidden, oldKey := changeEnv, stdinStream, isTerminal, readHidden, newBackupKey
	t.Cleanup(func() {
		changeEnv, stdinStream, isTerminal, readHidden, newBackupKey = old, oldIn, oldTerm, oldHidden, oldKey
	})
	changeEnv = changeEnvironment{
		registry: func() *hostchange.Registry { return reg }, exec: f.exec, journalDir: filepath.Join(t.TempDir(), "host", "journal"),
		ownerUID: os.Getuid(), now: func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		sudoUID: func() int { return 1000 }, record: func(hostchange.AuditEntry) error { return nil },
	}
	term := filepath.Join(t.TempDir(), "terminal")
	if err := os.WriteFile(term, []byte(answer(key)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdinStream = func() io.Reader {
		in, err := os.Open(term)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { in.Close() })
		return in
	}
	isTerminal = func(*os.File) bool { return true }
	readHidden = func(*os.File) ([]byte, error) { return []byte(password), nil }
	newBackupKey = func() (string, error) { return key, nil }
	return f
}

var sftpAdd = []string{"backup", "target", "add", "box", "sftp", "host=backup.example.org", "user=u100", "auth=password", "path=backups"}

func TestBackupTargetAddHandsTheConfirmedKeyAndTheAccessToTheAction(t *testing.T) {
	password := inventedSecret(t)
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, password)
	code, out, errOut := run(t, append(sftpAdd, "--confirm", "--output", "json")...)
	if code != 0 || decode(t, out)["result"] != "applied" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	in, err := backuptarget.ParseInput(f.input)
	if err != nil || in.Key != f.key || in.Access.Password != password {
		t.Fatalf("input %+v %v", in, err)
	}
	if !strings.Contains(errOut, "\n    "+f.key+"\n") || strings.Contains(out, f.key) || strings.Contains(out, password) || strings.Contains(errOut, password) {
		t.Fatalf("the key must show once on the terminal only: stdout %q, stderr %q", out, errOut)
	}
}

func TestBackupTargetAddWithoutConfirmationSetsUpNothing(t *testing.T) {
	f := newBackupCLIFixture(t, func(string) string { return "nope" }, inventedSecret(t))
	code, _, errOut := run(t, append(sftpAdd, "--confirm")...)
	if code == 0 || !strings.Contains(errOut, "confirmation-declined") || f.input != nil || len(f.exec.calls) != 0 {
		t.Fatalf("code %d, stderr %q, input %q, calls %v", code, errOut, f.input, f.exec.calls)
	}
}

func TestBackupTargetAddWithoutConfirmShowsThePlanAndAsksNothing(t *testing.T) {
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
	readHidden = func(*os.File) ([]byte, error) { t.Fatal("asked for a secret"); return nil, nil }
	code, _, errOut := run(t, sftpAdd...)
	if code != 2 || !strings.Contains(errOut, "demo-init box") || strings.Contains(errOut, f.key) || len(f.exec.calls) != 0 {
		t.Fatalf("code %d, stderr %q, calls %v", code, errOut, f.exec.calls)
	}
}

func TestBackupTargetAddRefusesBadArgumentsAndAnAgent(t *testing.T) {
	newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
	for _, args := range [][]string{
		{"backup", "target", "add", "Box", "local", "path=/srv/backup", "--confirm"},
		{"backup", "target", "add", "box", "local", "path=srv", "--confirm"},
		{"backup", "target", "add", "box", "local", "path=/srv/backup", "--ssh-key-file", "/root/key", "--confirm"},
		{"backup", "target", "add", "box", "sftp", "host=backup.example.org", "user=u1", "auth=key", "path=b", "--confirm"},
	} {
		if code, _, errOut := run(t, args...); code != 2 {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if code, _, errOut := run(t, "backup", "target", "add", "box", "local", "path=/srv/backup", "--confirm", "--agent"); code == 0 ||
		!strings.Contains(errOut, "person") {
		t.Errorf("agent: code %d, stderr %q", code, errOut)
	}
}

func TestBackupTargetAddPassesTheChosenToolAndRefusesBorgWhereItCannotGo(t *testing.T) {
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
	if code, _, errOut := run(t, "backup", "target", "add", "disk", "local", "path=/srv/backup", "--tool", "borg", "--confirm"); code != 0 ||
		!slices.Equal(f.args, []string{"disk", "local", "path=/srv/backup", "tool=borg"}) {
		t.Fatalf("code %d, stderr %q, args %q", code, errOut, f.args)
	}
	f.args = nil
	if code, _, _ := run(t, "backup", "target", "add", "disk", "local", "path=/srv/backup", "--confirm"); code != 0 ||
		!slices.Equal(f.args, []string{"disk", "local", "path=/srv/backup"}) {
		t.Fatalf("code %d, args %q", code, f.args)
	}
	f.args = nil
	code, _, errOut := run(t, "backup", "target", "add", "cloud", "s3", "endpoint=https://s3.example.com", "bucket=demo-backups", "--tool", "borg", "--confirm")
	if code != 2 || !strings.Contains(errOut, "needs restic") || f.args != nil {
		t.Fatalf("code %d, stderr %q, args %q", code, errOut, f.args)
	}
}

func TestBackupTargetShowKeyReportsTheKey(t *testing.T) {
	f := newBackupCLIFixture(t, backuptarget.ConfirmPart, "")
	code, out, errOut := run(t, "backup", "target", "show-key", "box", "--confirm", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	m := decode(t, out)
	if m["key"] != f.key || strings.Contains(errOut, f.key) || strings.Contains(fmt.Sprint(m["commands"]), f.key) {
		t.Fatalf("report %v, stderr %q", m, errOut)
	}
}

func TestBackupTargetListShowsNoSecret(t *testing.T) {
	useHostFixture(t, 1000)
	path := filepath.Join(t.TempDir(), "backup.json")
	old := backupTargetsFile
	backupTargetsFile = func() string { return path }
	t.Cleanup(func() { backupTargetsFile = old })
	s3, err := backuptarget.ParseArgs("s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups"})
	if err != nil {
		t.Fatal(err)
	}
	borg := backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/borg", Tool: backuptarget.ToolBorg}
	data, _ := backuptarget.NewState().With("cloud", &s3).With("disk", &borg).Marshal()
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "backup", "target", "list", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("%q %v", out, err)
	}
	r := rows[0]
	if r["name"] != "cloud" || r["tool"] != "restic" || r["repository"] != "s3:https://s3.example.com/demo-backups" || r["login"] != "access-key" ||
		r["access_file"] != "/etc/credstore.encrypted/qhost-backup-cloud.access" {
		t.Fatalf("%v", r)
	}
	if rows[1]["tool"] != "borg" || rows[1]["repository"] != "/srv/borg" {
		t.Fatalf("%v", rows[1])
	}
	sameAsCommand(t, "backup.target.list", `{}`, "backup", "target", "list")
}
