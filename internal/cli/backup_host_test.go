package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useHostBackup(t *testing.T, euid int) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "etc", "backup.json")
	oldFile, oldEuid := backupHostFile, backupEuid
	backupHostFile, backupEuid = func() string { return file }, func() int { return euid }
	t.Cleanup(func() { backupHostFile, backupEuid = oldFile, oldEuid })
	return file
}

func TestBackupHostOffOnShow(t *testing.T) {
	file := useHostBackup(t, 0)
	state := func(args ...string) map[string]any {
		t.Helper()
		code, out, stderr := run(t, append([]string{"stack", "backup", "host"}, append(args, "--output", "json")...)...)
		if code != 0 {
			t.Fatalf("%v: %d %s", args, code, stderr)
		}
		return objectOf(t, out)
	}
	if got := state("show"); got["host_backups"] != "on" || got["file"] != file {
		t.Fatalf("initial = %v", got)
	}
	if got := state("off"); got["host_backups"] != "off" {
		t.Fatalf("off = %v", got)
	}
	if got := state("show"); got["host_backups"] != "off" {
		t.Fatalf("show after off = %v", got)
	}
	if got := state("on"); got["host_backups"] != "on" {
		t.Fatalf("on = %v", got)
	}
}

func TestBackupHostChangeNeedsRootAndKeepsADamagedFile(t *testing.T) {
	file := useHostBackup(t, 1000)
	if code, _, stderr := run(t, "stack", "backup", "host", "off"); code == 0 || !strings.Contains(stderr, "sudo") {
		t.Fatalf("non-root: %d %s", code, stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a file was written without root")
	}
	useHostBackup(t, 0)
	file = backupHostFile()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, "stack", "backup", "host", "on"); code == 0 || !strings.Contains(stderr, "was not changed") {
		t.Fatalf("damaged: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(file); string(b) != "{broken" {
		t.Fatalf("file = %q", b)
	}
	if code, out, _ := run(t, "stack", "backup", "host", "show", "--output", "json"); code != 0 || objectOf(t, out)["warning"] == nil {
		t.Fatalf("show of a damaged file: %d %s", code, out)
	}
}
