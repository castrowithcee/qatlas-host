package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
)

// startBackupStacks starts the service on a working copy whose stacks show each source of a backup: demo-stack
// has a backup section, plain-stack has none but data/ and a named volume, and broken-stack is off.
func startBackupStacks(t *testing.T) {
	t.Helper()
	e := startRepoService(t)
	e.git.Files["plain-stack/compose.yaml"] = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_APP_VERSION}\nvolumes:\n  db: {}\n  files: {}\n"
	e.git.Files["plain-stack/data/file.txt"] = "x\n"
	e.git.Files[servicetest.Settings("demo-stack")] = "version: 1\nbackup:\n  paths: [data/db]\n  retention:\n    keep: 5\n"
	e.git.Files[servicetest.Settings("broken-stack")] = "version: 1\nbackup:\n  enabled: false\n"
	if code, _, stderr := run(t, "repo", "set", e.srv.URL(), "--dir", e.dir, "--fingerprint", e.srv.Key().Fingerprint); code != 0 {
		t.Fatalf("repo set: %d %s", code, stderr)
	}
}

func backupOf(t *testing.T, stack string) map[string]any {
	t.Helper()
	code, out, stderr := run(t, "stack", "settings", stack, "--output", "json")
	if code != 0 {
		t.Fatalf("settings %s: %d %s", stack, code, stderr)
	}
	b, _ := objectOf(t, out)["backup"].(map[string]any)
	return b
}

func TestStackSettingsShowsWhereTheBackupComesFrom(t *testing.T) {
	startBackupStacks(t)
	if b := backupOf(t, "plain-stack"); b["source"] != "default" || b["keep"] != float64(3) ||
		len(b["paths"].([]any)) != 1 || b["paths"].([]any)[0] != "data" || len(b["volumes"].([]any)) != 2 {
		t.Fatalf("default = %v", b)
	}
	if b := backupOf(t, "demo-stack"); b["source"] != "configured" || b["keep"] != float64(5) || b["paths"].([]any)[0] != "data/db" {
		t.Fatalf("configured = %v", b)
	}
	if b := backupOf(t, "broken-stack"); b["source"] != "off-stack" || b["paths"] != nil {
		t.Fatalf("off-stack = %v", b)
	}
}

func TestStackSettingsTableAndHostSwitchShowTheBackup(t *testing.T) {
	startBackupStacks(t)
	code, out, _ := run(t, "stack", "settings", "plain-stack")
	for _, want := range []string{"BACKUP_SOURCE", "default", "paths: data; volumes: db,files; keep: 3"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("table lacks %q: %d %q", want, code, out)
		}
	}
	testHostBackupOff.Store(true)
	t.Cleanup(func() { testHostBackupOff.Store(false) })
	if b := backupOf(t, "plain-stack"); b["source"] != "off-host" || b["keep"] != nil {
		t.Fatalf("off-host = %v", b)
	}
	if _, out, _ := run(t, "stack", "settings", "plain-stack"); strings.Contains(out, "BACKUP_SAVES") {
		t.Fatalf("off-host shows what it saves: %q", out)
	}
}

func TestStatusShowsTheHostBackupSwitch(t *testing.T) {
	startBackupStacks(t)
	_, out, _ := run(t, "status", "--output", "json")
	if got := objectOf(t, out)["backups"]; got != "on" {
		t.Fatalf("backups = %v in %q", got, out)
	}
	testHostBackupOff.Store(true)
	t.Cleanup(func() { testHostBackupOff.Store(false) })
	_, out, _ = run(t, "status", "--output", "json")
	if got := objectOf(t, out)["backups"]; got != "off" {
		t.Fatalf("backups = %v in %q", got, out)
	}
}

func TestBackupAppliesCountsTheDefaultAndNotTheSwitches(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   bool
	}{{"configured", true}, {"default", true}, {"off-stack", false}, {"off-host", false}, {"none", false}} {
		if got := backupApplies(control.StackSettingsResult{Backup: &control.BackupOrigin{Source: tc.source}}); got != tc.want {
			t.Errorf("%s = %v", tc.source, got)
		}
	}
}

func TestBackupAppliesFallsBackToTheSectionForAnOlderService(t *testing.T) {
	section := &control.StackSettings{Version: 1, Backup: &control.StackBackupSettings{}}
	if !backupApplies(control.StackSettingsResult{Settings: section}) || backupApplies(control.StackSettingsResult{}) {
		t.Fatal("an answer without origin must be read by the backup section")
	}
}

func TestGrantPlanCountsTheDefaultBackup(t *testing.T) {
	e := startGrantService(t)
	if code, _, stderr := run(t, "stack", "settings", "remove", "plain-stack"); code != 0 {
		t.Fatalf("settings remove: %d %s", code, stderr)
	}
	if err := os.MkdirAll(filepath.Join(e.dir, "plain-stack", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan := func() string {
		_, _, stderr := run(t, "grant", "add", "demo-admin", "stack.restart", "plain-stack")
		return stderr
	}
	if got := plan(); !strings.Contains(got, "backup: set up") {
		t.Fatalf("the default backup is not shown as set up:\n%s", got)
	}
	testHostBackupOff.Store(true)
	t.Cleanup(func() { testHostBackupOff.Store(false) })
	if got := plan(); !strings.Contains(got, "backup: not set up") {
		t.Fatalf("a backup the host switched off is shown as set up:\n%s", got)
	}
}

func TestStackCheckJSONNamesTheBackupSource(t *testing.T) {
	startBackupStacks(t)
	_, out, _ := run(t, "stack", "check", "plain-stack", "--output", "json")
	for _, st := range objectOf(t, out)["stacks"].([]any) {
		for _, f := range st.(map[string]any)["functions"].([]any) {
			fn := f.(map[string]any)
			if fn["function"] == "backup" && fn["source"] == "default" && strings.Contains(fn["reason"].(string), "the default backup saves") {
				return
			}
		}
	}
	t.Fatalf("no default backup source in %q", out)
}
