package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
)

// backupOf returns the backup member of the settings in a JSON answer.
func settingsBackup(t *testing.T, out string) map[string]any {
	t.Helper()
	b, _ := settingsOfOutput(t, out)["backup"].(map[string]any)
	return b
}

func TestStackSettingsKeepBackupEnabledFalse(t *testing.T) {
	e := startSettingsService(t)
	for _, tc := range []struct{ name, in string }{
		{"switch only", "version: 1\nbackup: {enabled: false}\n"},
		{"section and switch", "version: 1\nbackup:\n  enabled: false\n  paths: [data/db]\n"},
	} {
		code, out, stderr := runWithStdin(t, tc.in, "stack", "settings", "set", "plain-stack", "--file", "-", "--output", "json")
		if code != 0 || settingsBackup(t, out)["enabled"] != false {
			t.Fatalf("%s: set: %d %q %s", tc.name, code, out, stderr)
		}
		written, err := os.ReadFile(filepath.Join(e.dir, filepath.FromSlash(servicetest.Settings("plain-stack"))))
		if err != nil || !strings.Contains(string(written), "enabled: false") {
			t.Fatalf("%s: file = %q, %v", tc.name, written, err)
		}
		code, out, stderr = run(t, "stack", "settings", "plain-stack", "--output", "json")
		if code != 0 || settingsBackup(t, out)["enabled"] != false {
			t.Fatalf("%s: get: %d %q %s", tc.name, code, out, stderr)
		}
		if code, text, _ := run(t, "stack", "settings", "plain-stack"); code != 0 || !strings.Contains(text, "BACKUP.ENABLED") {
			t.Fatalf("%s: table: %d %q", tc.name, code, text)
		}
		// Round trip: what get shows is accepted by set and changes nothing.
		code, out, stderr = runWithStdin(t, settingsJSON(t, out), "stack", "settings", "set", "plain-stack", "--file", "-", "--output", "json")
		if got := objectOf(t, out); code != 0 || got["changed"] != false || settingsBackup(t, out)["enabled"] != false {
			t.Fatalf("%s: round trip: %d %q %s", tc.name, code, out, stderr)
		}
	}
}

// settingsJSON is the settings member of a get answer, as a file for set.
func settingsJSON(t *testing.T, out string) string {
	t.Helper()
	b, err := json.Marshal(settingsOfOutput(t, out))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStackSettingsApproveKeepsBackupEnabledFalse(t *testing.T) {
	useFolderHost(t)
	content := settingsContent()
	off := false
	content.Settings.Backup.Enabled = &off
	env := &settingsEnv{content: content, current: func(int) *control.StackSettings { return nil }}
	startSettingsEnv(t, env)
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if b := env.set.Settings.Backup; b == nil || b.Enabled == nil || *b.Enabled || !strings.Contains(stderr, "backup.enabled") {
		t.Fatalf("set %+v, stderr %q", env.set, stderr)
	}
}
