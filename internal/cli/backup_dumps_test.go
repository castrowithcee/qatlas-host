package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

func dumpsAnswer(dumps ...control.DumpInfo) fakeHandlers {
	return fakeHandlers{control.BackupDumpsCommand: func(json.RawMessage) any { return control.BackupDumpsResult{Dumps: dumps} }}
}

func TestBackupDumpsAsksEveryDeployServiceAndFailsWhenADumpFailed(t *testing.T) {
	useHostFixture(t, 0)
	d := useFolderHost(t)
	summary := filepath.Join(t.TempDir(), "dumps")
	t.Cleanup(func(old string) func() { return func() { dumpsSummaryPath = old } }(dumpsSummaryPath))
	dumpsSummaryPath = summary
	eps := engineHost(t, d, "alice")
	startFakeService(t, dumpsAnswer(control.DumpInfo{Stack: "demo-stack", Service: "db", Kind: "postgresql", State: control.DumpSaved,
		File: "/var/lib/qhost-deploy/dumps/demo-stack/db.sql", Size: 7}))
	serveFake(t, eps["alice"], dumpsAnswer(control.DumpInfo{Stack: "shop", Service: "db", Kind: "mariadb", State: control.DumpFailed,
		Error: "access denied: password hunter2"}))

	code, stdout, stderr := run(t, "backup", "dumps", "--output", "json")
	if code == 0 || !strings.Contains(stderr, "shop/db (rootless:alice)") || strings.Contains(stderr, "demo-stack/db") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	sum, ok, err := backuprun.ReadDumps(summary)
	if err != nil || !ok || len(sum.Entries) != 2 || len(sum.Failed()) != 1 || sum.Failed()[0].Stack != "shop" {
		t.Fatalf("summary %+v, %v, %v", sum, ok, err)
	}
	if raw, _ := os.ReadFile(summary); strings.Contains(string(raw), "hunter2") || strings.Contains(string(raw), "denied") {
		t.Fatalf("the summary holds the text of the error: %s", raw)
	}
	for _, want := range []string{`"engine":"system"`, `"file":"/var/lib/qhost-deploy/dumps/demo-stack/db.sql"`, `"engine":"rootless:alice"`, `"error":"access denied: password hunter2"`} {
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

func TestBackupDumpsLastShowsTheWayOfEachStackWithoutRoot(t *testing.T) {
	useHostFixture(t, 1000)
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	at := time.Date(2026, 3, 1, 3, 0, 0, 0, time.UTC)
	startFakeService(t, fakeHandlers{control.BackupDumpsLastCommand: func(json.RawMessage) any {
		return control.BackupDumpsLastResult{Finished: at, Stacks: []control.DumpStackState{
			{Stack: "demo-stack", Way: control.DumpWayDump, Kinds: []string{"postgresql"}, State: control.DumpSaved}}}
	}})
	serveFake(t, eps["alice"], fakeHandlers{control.BackupDumpsLastCommand: func(json.RawMessage) any {
		return control.BackupDumpsLastResult{Stacks: []control.DumpStackState{{Stack: "shop", Way: control.DumpWayStop}}}
	}})
	code, out, errOut := run(t, "backup", "dumps", "--last", "--output", "json")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{`"way":"dump"`, `"databases":"postgresql"`, `"last_run":"2026-03-01T03:00:00Z"`, `"engine":"rootless:alice"`, `"way":"stop"`} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %s:\n%s", want, out)
		}
	}
}
