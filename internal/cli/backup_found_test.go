package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// at keeps "@" out of fixed text, so no test value looks like an address.
const at = "@"

func TestBackupFoundListsForeignBackups(t *testing.T) {
	useHostFixture(t, 1000)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc/cron.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	cron := "30 2 * * * root restic -r rest:https://demo:" + "pw" + at + "backup.example.invalid/h backup /etc\n"
	if err := os.WriteFile(filepath.Join(root, "etc/cron.d/backup"), []byte(cron), 0o644); err != nil {
		t.Fatal(err)
	}
	old := backupFoundRoot
	backupFoundRoot = root
	t.Cleanup(func() { backupFoundRoot = old })
	code, out, _ := run(t, "backup", "found", "--output", "json")
	for _, want := range []string{`"tool":"restic"`, `"trigger":"cron"`, `"source":"/etc/cron.d/backup"`,
		`"repository":"rest:https://demo` + at + `backup.example.invalid/h"`, `"schedule":"30 2 * * *"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if code != 0 || strings.Contains(out, "demo:") {
		t.Fatalf("code %d, out %s", code, out)
	}
}
