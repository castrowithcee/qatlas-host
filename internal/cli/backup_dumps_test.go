package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func dumpsAnswer(dumps ...control.DumpInfo) fakeHandlers {
	return fakeHandlers{control.BackupDumpsCommand: func(json.RawMessage) any { return control.BackupDumpsResult{Dumps: dumps} }}
}

func TestBackupDumpsAsksEveryDeployServiceAndFailsWhenADumpFailed(t *testing.T) {
	useHostFixture(t, 0)
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, dumpsAnswer(control.DumpInfo{Stack: "demo-stack", Service: "db", Kind: "postgresql", State: control.DumpSaved,
		File: "/var/lib/qhost-deploy/dumps/demo-stack/db.sql", Size: 7}))
	serveFake(t, eps["alice"], dumpsAnswer(control.DumpInfo{Stack: "shop", Service: "db", Kind: "mariadb", State: control.DumpFailed,
		Error: "access denied"}))

	code, stdout, stderr := run(t, "backup", "dumps", "--output", "json")
	if code == 0 || !strings.Contains(stderr, "shop/db (rootless:alice)") || strings.Contains(stderr, "demo-stack/db") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{`"engine":"system"`, `"file":"/var/lib/qhost-deploy/dumps/demo-stack/db.sql"`, `"engine":"rootless:alice"`, `"error":"access denied"`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the output lacks %s:\n%s", want, stdout)
		}
	}
}

func TestBackupDumpsNamesADeployServiceThatCannotBeAsked(t *testing.T) {
	useHostFixture(t, 0)
	d := useFolderHost(t)
	engineHost(t, d, "alice")
	startFakeService(t, dumpsAnswer())
	code, _, stderr := run(t, "backup", "dumps")
	if code == 0 || !strings.Contains(stderr, "the deploy service of the rootless:alice engine could not be asked") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestBackupDumpsNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	if code, _, stderr := run(t, "backup", "dumps"); code == 0 || !strings.Contains(stderr, "root") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}
