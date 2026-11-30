package stackcheck

import (
	"context"
	"strings"
	"testing"
)

func TestDefaultBackupFunctions(t *testing.T) {
	data := map[string]string{"data/file.txt": "x", settingsKey: "version: 1\n"}
	for _, tc := range []struct {
		name     string
		files    map[string]string
		hostOff  bool
		fn       string
		works    bool
		contains string
		source   string
		action   string
	}{
		{"data and volumes", with(demoFiles(), with(data, map[string]string{"compose.yaml": goodCompose + "volumes:\n  state: {}\n"})),
			false, FuncBackup, true, "the default backup saves the data directory data and the volumes state; set backup in the stack settings to change it, or backup.enabled: false", "default", ""},
		{"no settings file", with(demoFiles(), map[string]string{"data/file.txt": "x"}), false, FuncBackup, true, "the default backup saves the data directory data;", "default", ""},
		{"no settings, host off", with(demoFiles(), map[string]string{"data/file.txt": "x"}), true, FuncBackup, false, "switched off for the host", "off-host", "sudo qhost stack backup host on"},
		{"rollback restores", with(demoFiles(), data), false, FuncRollback, true, "restores the backup", "", ""},
		{"switched off by the stack", with(demoFiles(), with(data, map[string]string{settingsKey: "version: 1\nbackup:\n  enabled: false\n"})),
			false, FuncBackup, false, "backup.enabled is false", "off-stack", "Remove backup.enabled: false"},
		{"switched off by the host", with(demoFiles(), data), true, FuncBackup, false, "switched off for the host", "off-host", "sudo qhost stack backup host on"},
		{"no rollback data when off", with(demoFiles(), data), true, FuncRollback, false, "leaves the data", "", "sudo qhost stack backup host on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs, err := Check(context.Background(), load(t, tc.files), fakeGit{}, true, HostBackupOff(tc.hostOff))
			if err != nil {
				t.Fatal(err)
			}
			if f := function(rs[0], tc.fn); f.Works != tc.works || !strings.Contains(f.Reason, tc.contains) ||
				f.Source != tc.source || !strings.Contains(f.Action, tc.action) {
				t.Fatalf("%s = %+v", tc.fn, f)
			}
		})
	}
}

func TestConfiguredBackupNamesNoDefault(t *testing.T) {
	files := with(demoFiles(), map[string]string{"data/file.txt": "x", settingsKey: "version: 1\nbackup:\n  paths: [data]\n"})
	rs, err := Check(context.Background(), load(t, files), fakeGit{}, true)
	if err != nil {
		t.Fatal(err)
	}
	f := function(rs[0], FuncBackup)
	if !f.Works || f.Source != "configured" || f.Reason != "a backup saves the data directories data" {
		t.Fatalf("backup = %+v", f)
	}
}
