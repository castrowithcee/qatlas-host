package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The backup form does not show backup.database, so saving the form must not drop it.
func TestBackupFormKeepsTheDatabaseSetting(t *testing.T) {
	s := control.StackSettings{Version: 2, Backup: &control.StackBackupSettings{Paths: []string{"data/db"}, Database: "stop"}}
	backupEdit(backupValues{paths: []string{"data/files"}, keep: 5})(&s)
	if s.Backup.Database != "stop" || s.Backup.Paths[0] != "data/files" {
		t.Fatalf("backup = %+v", s.Backup)
	}
	var none control.StackSettings
	backupEdit(backupValues{paths: []string{"data/db"}})(&none)
	if none.Backup.Database != "" {
		t.Fatalf("backup = %+v", none.Backup)
	}
}
