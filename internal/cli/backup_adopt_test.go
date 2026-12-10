package cli

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// useForeignBackup runs as root with a cron line of tool below a temporary root and a terminal whose hidden input is
// key; it returns the id of the backup.
func useForeignBackup(t *testing.T, tool, key string) string {
	t.Helper()
	useHostFixture(t, 0)
	useHostWindow(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc/cron.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	line := "15 3 * * * root " + tool + " -r /srv/restic-repo backup /etc\n"
	if err := os.WriteFile(filepath.Join(root, "etc/cron.d/backup"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	oldRoot, oldIn, oldTerm, oldHidden := backupFoundRoot, stdinStream, isTerminal, readHidden
	t.Cleanup(func() { backupFoundRoot, stdinStream, isTerminal, readHidden = oldRoot, oldIn, oldTerm, oldHidden })
	backupFoundRoot = root
	stdinStream = func() io.Reader { return os.Stdin }
	isTerminal = func(*os.File) bool { return true }
	readHidden = func(*os.File) ([]byte, error) { return []byte(key), nil }
	return backupforeign.Detect(root).Findings[0].ID
}

func TestBackupAdoptHandsTheTypedKeyToTheAction(t *testing.T) {
	key := inventedSecret(t)
	id := useForeignBackup(t, "restic", key)
	var args []string
	var input []byte
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionBackupAdopt, WantsSecret: true,
		Plan: func(a []string, secret []byte) (hostchange.Plan, error) {
			args, input = a, secret
			return hostchange.Plan{Sentence: "Take over.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-adopt"}}}}, nil
		}}); err != nil {
		t.Fatal(err)
	}
	old := changeEnv
	t.Cleanup(func() { changeEnv = old })
	exec := &backupExec{}
	changeEnv = changeEnvironment{
		registry: func() *hostchange.Registry { return reg }, exec: exec, journalDir: filepath.Join(t.TempDir(), "host", "journal"),
		ownerUID: os.Getuid(), now: func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		sudoUID: func() int { return 1000 }, record: func(hostchange.AuditEntry) error { return nil },
	}
	code, out, errOut := run(t, "backup", "adopt", id, "old", "local", "path=/srv/restic-repo", "--confirm")
	if code != 0 || len(exec.calls) != 1 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if !slices.Equal(args[:5], []string{id, "restic", "cron", "/etc/cron.d/backup", "old"}) || !slices.Equal(args[8:], []string{"local", "path=/srv/restic-repo"}) {
		t.Errorf("args %q", args)
	}
	in, err := backuptarget.ParseExistingInput(input)
	if err != nil || in.Key != key {
		t.Fatalf("input %v", err)
	}
	if strings.Contains(out+errOut, key) {
		t.Fatal("the key is shown")
	}
}

func TestBackupAdoptGivesBorgItsToolAndRefusesBeforeAskingAnything(t *testing.T) {
	id := useForeignBackup(t, "borg", "")
	readHidden = func(*os.File) ([]byte, error) { t.Fatal("asked for a secret"); return nil, nil }
	code, _, errOut := run(t, "backup", "adopt", id, "old", "local", "path=/srv/restic-repo")
	if code != 2 || !strings.Contains(errOut, "tool=borg") {
		t.Errorf("borg preview: code %d, stderr %q", code, errOut)
	}
	code, _, errOut = run(t, "backup", "adopt", id, "old", "s3", "endpoint=https://s3.example.com", "bucket=demo-backups", "--confirm")
	if code == 0 || !strings.Contains(errOut, "borg reaches only") {
		t.Errorf("borg on S3: code %d, stderr %q", code, errOut)
	}
	code, _, errOut = run(t, "backup", "adopt", "0123456789ab", "old", "local", "path=/srv/restic-repo", "--confirm")
	if code == 0 || !strings.Contains(errOut, "backup found") {
		t.Errorf("unknown id: code %d, stderr %q", code, errOut)
	}
}
