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
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func fakeBackup(res control.HostBackupResult) fakeHandlers {
	return fakeHandlers{control.HostBackupCommand: func(json.RawMessage) any { return res }}
}

func TestBackupStatusShowsTargetScheduleAndTheLastResult(t *testing.T) {
	useHostFixture(t, 1000)
	useHostWindow(t)
	startFakeService(t, fakeHandlers{})
	at := time.Date(2026, 3, 1, 3, 0, 0, 0, time.UTC)
	startFakeHostService(t, fakeBackup(control.HostBackupResult{Enabled: true, Target: "disk", Notice: control.BackupNoticeFailed,
		Last: &control.HostBackupRun{Target: "disk", Finished: at, Seconds: 90, FailedStep: "backup", Error: "repository is locked", Bytes: 10240, Added: 2048, DumpsFailed: []string{"shop/db"}}}))
	code, out, errOut := run(t, "backup", "status", "--output", "json")
	for _, want := range []string{`"enabled":true`, `"target":"disk"`, `"notice":"failed"`, `"last_result":"failed"`, `"last_finished":"2026-03-01T03:00:00Z"`,
		`"last_duration":"1m30s"`, `"last_size":"10.0K"`, `"last_new_data":"2.0K"`, `"last_failed_step":"backup"`, `"last_error":"repository is locked"`, `"last_dumps_failed":"shop/db"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if code != 0 || errOut != "" || strings.Contains(out, `"schedule":""`) {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestBackupStatusNamesTheToolOfTheTarget(t *testing.T) {
	useHostFixture(t, 1000)
	path := filepath.Join(t.TempDir(), "backup.json")
	old := backupTargetsFile
	backupTargetsFile = func() string { return path }
	t.Cleanup(func() { backupTargetsFile = old })
	box := backuptarget.Target{Kind: backuptarget.KindLocal, Path: "/srv/borg", Tool: backuptarget.ToolBorg}
	data, _ := backuptarget.NewState().With("box", &box).Marshal()
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeBackup(control.HostBackupResult{Enabled: true, Target: "box"}))
	if code, out, _ := run(t, "backup", "status", "--output", "json"); code != 0 || !strings.Contains(out, `"tool":"borg"`) {
		t.Errorf("code %d, out %q", code, out)
	}
}

func TestBackupStatusWithoutAResultSaysSo(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeBackup(control.HostBackupResult{Notice: control.BackupNoticeMissing}))
	if code, out, _ := run(t, "backup", "status", "--output", "json"); code != 0 || !strings.Contains(out, `"enabled":false`) || !strings.Contains(out, `"last_result":"none"`) {
		t.Errorf("code %d, out %q", code, out)
	}
}

func TestBackupSnapshotsListNewestFirstAndWarnAboutAListThatWasNotRefreshed(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	at := time.Date(2026, 3, 1, 3, 0, 0, 0, time.UTC)
	startFakeHostService(t, fakeBackup(control.HostBackupResult{SnapshotsError: "repository is locked", Snapshots: []control.HostBackupSnapshot{
		{ID: "89abcdef", Time: at.Add(24 * time.Hour)}, {ID: "01234567", Time: at, Bytes: 10240, Added: 2048}}}))
	code, out, errOut := run(t, "backup", "snapshots", "--output", "json")
	if code != 0 || !strings.Contains(out, `"id":"89abcdef"`) || !strings.Contains(out, `"size":"10.0K"`) || !strings.Contains(out, `"time":"2026-03-02T03:00:00Z"`) ||
		strings.Index(out, "89abcdef") > strings.Index(out, "01234567") || !strings.Contains(errOut, "not refreshed: repository is locked") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
}

func TestBackupStatusNeedsAnAdministrator(t *testing.T) {
	useHostFixture(t, 1001)
	for _, c := range []string{"status", "snapshots"} {
		if code, _, errOut := run(t, "backup", c); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
			t.Errorf("%s: code %d, stderr %q", c, code, errOut)
		}
	}
}

func TestBackupStatusListsTheScopeFromTheDefault(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeBackup(control.HostBackupResult{}))
	code, out, _ := run(t, "backup", "status", "--output", "json")
	if want := `"scope":"` + strings.Join(backuprun.DefaultInclude, ", ") + `"`; code != 0 || !strings.Contains(out, want) {
		t.Errorf("code %d, want %s in %q", code, want, out)
	}
}
