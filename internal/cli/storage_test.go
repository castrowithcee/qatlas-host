package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func storageHandlers(stores ...control.StorageInfo) fakeHandlers {
	return fakeHandlers{control.StorageCommand: func(json.RawMessage) any { return control.StorageResult{Stores: stores} }}
}

func TestStorageShowListsHostAndInstancesAndNamesAnUnreachableOne(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice", "bob")
	oldest := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	startFakeService(t, storageHandlers(control.StorageInfo{Key: "audit", Name: "Action log", SizeBytes: 2048, Oldest: &oldest,
		Retention: control.StorageRetention{Seconds: 90 * 86400}}))
	serveFake(t, eps["alice"], storageHandlers(control.StorageInfo{Key: "deploy/state.json", Name: "Run history", SizeBytes: 10,
		Retention: control.StorageRetention{Count: 50}}))
	startFakeHostService(t, storageHandlers(control.StorageInfo{Key: "metrics.db", Name: "Usage history", SizeBytes: 3 << 20}))

	code, stdout, stderr := run(t, "storage", "show", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stderr, "warning: the deploy service of the rootless:bob engine could not be asked (not running)") {
		t.Fatalf("no warning: %q", stderr)
	}
	rows := rowsOf(t, stdout)
	if len(rows) != 3 || rows[0]["service"] != "host" || rows[1]["service"] != "system" || rows[2]["service"] != "rootless:alice" {
		t.Fatalf("rows = %v", rows)
	}
	if rows[0]["retention"] != "none" || rows[0]["size"] != "3.0M" || rows[0]["oldest"] != "" {
		t.Fatalf("host row = %v", rows[0])
	}
	if rows[1]["retention"] != "90d" || rows[1]["oldest"] != "2026-01-02T03:04:05Z" || rows[1]["size_bytes"] != float64(2048) {
		t.Fatalf("system row = %v", rows[1])
	}
	if rows[2]["retention"] != "50 entries" {
		t.Fatalf("instance row = %v", rows[2])
	}
}

func TestStorageShowNamesAHostServiceThatIsNotRunning(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, storageHandlers(control.StorageInfo{Key: "audit", Name: "Action log"}))
	code, stdout, stderr := run(t, "storage", "show", "--output", "json")
	if code != 0 || !strings.Contains(stderr, "warning: the host service could not be asked (not running)") || !strings.Contains(stdout, "Action log") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func cleanupHandlers(infos ...control.StorageCleanupInfo) fakeHandlers {
	return fakeHandlers{control.StorageCleanupCommand: func(json.RawMessage) any { return control.StorageCleanupResult{Stores: infos} }}
}

func TestStorageCleanNeedsRoot(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, fakeHandlers{control.StorageCleanupCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	startFakeHostService(t, fakeHandlers{control.StorageCleanupCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	code, stdout, stderr := run(t, "storage", "clean", "--yes")
	if code == 0 || stdout != "" || !strings.Contains(stderr, "sudo") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStorageCleanAsksWithoutYesAndShowsNoSpace(t *testing.T) {
	useFolderHost(t)
	system := startFakeService(t, cleanupHandlers(control.StorageCleanupInfo{Key: "audit", FreedBytes: 1024}))
	host := startFakeHostService(t, cleanupHandlers(control.StorageCleanupInfo{Key: "metrics.db", FreedBytes: 0,
		Code: control.CodeNoSpace, Message: "the folder has 1.0M free, the file needs 3.0M"}))
	if code, _, stderr := run(t, "storage", "clean"); code == 0 || !strings.Contains(stderr, "--yes") ||
		host.count(control.StorageCleanupCommand) != 0 || system.count(control.StorageCleanupCommand) != 0 {
		t.Fatalf("without --yes: code %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := run(t, "storage", "clean", "--yes", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	rows := rowsOf(t, stdout)
	if len(rows) != 2 || rows[0]["service"] != "host" || rows[0]["freed_bytes"] != float64(0) ||
		!strings.Contains(rows[0]["note"].(string), "too little free space") || rows[1]["freed"] != "1.0K" || rows[1]["note"] != "" || rows[0]["code"] != control.CodeNoSpace || rows[1]["code"] != "" || rows[0]["message"] != "the folder has 1.0M free, the file needs 3.0M" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestStorageCleanWithEngineLeavesOutTheHostService(t *testing.T) {
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, cleanupHandlers())
	host := startFakeHostService(t, cleanupHandlers())
	alice := serveFake(t, eps["alice"], cleanupHandlers(control.StorageCleanupInfo{Key: "audit"}))
	if code, _, stderr := run(t, "storage", "clean", "--yes", "--engine", "rootless:alice"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if host.count(control.StorageCleanupCommand) != 0 || alice.count(control.StorageCleanupCommand) != 1 {
		t.Fatal("the wrong services were asked")
	}
}

func TestStorageCleanReportsTheOthersAndFailsWhenAServiceIsUnreachable(t *testing.T) {
	useFolderHost(t)
	startFakeService(t, cleanupHandlers(control.StorageCleanupInfo{Key: "audit", FreedBytes: 5}))
	code, stdout, stderr := run(t, "storage", "clean", "--yes", "--output", "json")
	if code != 1 || !strings.Contains(stdout, "audit") || !strings.Contains(stderr, "the host service could not be asked") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
