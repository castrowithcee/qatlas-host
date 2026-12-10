package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestBackupEditSetsAndClearsTheDatabaseSetting(t *testing.T) {
	s := control.StackSettings{Version: 2, Backup: &control.StackBackupSettings{Paths: []string{"data/db"}, Database: "stop"}}
	backupEdit(backupValues{paths: []string{"data/files"}, keep: 5, database: "stop"})(&s)
	if s.Backup.Database != "stop" || s.Backup.Paths[0] != "data/files" {
		t.Fatalf("backup = %+v", s.Backup)
	}
	backupEdit(backupValues{paths: []string{"data/files"}})(&s)
	if s.Backup.Database != "" {
		t.Fatalf("backup = %+v", s.Backup)
	}
}

func TestBackupValuesShowTheStoredDatabaseSetting(t *testing.T) {
	s := control.StackSettings{Version: 2, Backup: &control.StackBackupSettings{Command: []string{"dump"}, Database: "command"}}
	r := backupValuesOf(s)
	if r.database != "command" {
		t.Fatalf("values = %+v", r)
	}
	if doc := backupDoc(r).(map[string]any)["backup"].(map[string]any); doc["database"] != "command" {
		t.Fatalf("doc = %+v", doc)
	}
}
