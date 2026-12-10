package stacks

import (
	"strings"
	"testing"
)

func TestBackupDatabaseSettingDefaultsToNoneAndOldSettingsStayAsTheyAre(t *testing.T) {
	for _, in := range []string{
		"version: 2\nbackup:\n  paths: [data/db]\n",
		"version: 2\nbackup:\n  enabled: false\n",
		"version: 2\nbackup:\n  paths: [data/db]\n  database: none\n",
	} {
		r, err := ParseSettings([]byte(in))
		if err != nil || r.Database != "" {
			t.Fatalf("%q: database %q, %v", in, r.Database, err)
		}
		if out, _ := EncodeSettings(r); strings.Contains(string(out), "database") {
			t.Errorf("%q writes the field:\n%s", in, out)
		}
	}
}

func TestBackupDatabaseSettingRoundTrips(t *testing.T) {
	for _, in := range []string{
		"version: 2\nbackup:\n  database: stop\n",
		"version: 2\nbackup:\n  enabled: false\n  database: stop\n",
		"version: 2\nbackup:\n  command: [dump-it, --all]\n  database: command\n",
	} {
		r, err := ParseSettings([]byte(in))
		if err != nil || r.Database == "" {
			t.Fatalf("%q: %+v, %v", in, r, err)
		}
		out, err := EncodeSettings(r)
		if err != nil {
			t.Fatal(err)
		}
		again, err := ParseSettings(out)
		if err != nil || again.Database != r.Database || again.BackupOff != r.BackupOff || (again.Backup == nil) != (r.Backup == nil) {
			t.Errorf("%q came back as %+v, %v:\n%s", in, again, err, out)
		}
	}
}

func TestBackupDatabaseSettingRefusals(t *testing.T) {
	for in, want := range map[string]string{
		"version: 2\nbackup:\n  database: sometimes\n":                   "backup.database: must be one of",
		"version: 2\nbackup:\n  paths: [data/db]\n  database: command\n": "command needs backup.command",
	} {
		if _, err := ParseSettings([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", in, err, want)
		}
	}
}
