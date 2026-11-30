package service

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestBackupOriginKeepsTheSourcesOfTheRules(t *testing.T) {
	for _, s := range [][2]string{
		{stacks.BackupConfigured, control.BackupSourceConfigured}, {stacks.BackupDefault, control.BackupSourceDefault},
		{stacks.BackupOffStack, control.BackupSourceOffStack}, {stacks.BackupOffHost, control.BackupSourceOffHost},
		{stacks.BackupNone, control.BackupSourceNone},
	} {
		if s[0] != s[1] {
			t.Errorf("%q is %q on the wire", s[0], s[1])
		}
	}
	o := backupOrigin(stacks.BackupPlan{Source: stacks.BackupDefault, Rules: &stacks.Backup{Paths: []string{"data"}, Volumes: []string{"db"}, Keep: 3}})
	if o.Source != "default" || len(o.Paths) != 1 || o.Volumes[0] != "db" || o.Keep != 3 {
		t.Fatalf("origin = %+v", o)
	}
	if o := backupOrigin(stacks.BackupPlan{Source: stacks.BackupOffHost}); o.Paths != nil || o.Keep != 0 {
		t.Fatalf("off origin = %+v", o)
	}
}
