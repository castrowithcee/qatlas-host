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
	}{
		{"data and volumes", with(demoFiles(), with(data, map[string]string{"compose.yaml": goodCompose + "volumes:\n  state: {}\n"})),
			false, FuncBackup, true, "data directories data and the volumes state"},
		{"no settings file", with(demoFiles(), map[string]string{"data/file.txt": "x"}), false, FuncBackup, true, "data directories data"},
		{"no settings, host off", with(demoFiles(), map[string]string{"data/file.txt": "x"}), true, FuncBackup, false, "switched off for the host"},
		{"rollback restores", with(demoFiles(), data), false, FuncRollback, true, "restores the backup"},
		{"switched off by the stack", with(demoFiles(), with(data, map[string]string{settingsKey: "version: 1\nbackup:\n  enabled: false\n"})),
			false, FuncBackup, false, "backup.enabled is false"},
		{"switched off by the host", with(demoFiles(), data), true, FuncBackup, false, "switched off for the host"},
		{"no rollback data when off", with(demoFiles(), data), true, FuncRollback, false, "leaves the data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs, err := Check(context.Background(), load(t, tc.files), fakeGit{}, true, HostBackupOff(tc.hostOff))
			if err != nil {
				t.Fatal(err)
			}
			if f := function(rs[0], tc.fn); f.Works != tc.works || !strings.Contains(f.Reason, tc.contains) {
				t.Fatalf("%s = %+v", tc.fn, f)
			}
		})
	}
}
