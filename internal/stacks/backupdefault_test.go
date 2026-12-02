package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const volumesCompose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n    volumes: [db-data:/var/db]\n" +
	"volumes:\n  db-data: {}\n  cache:\n  shared:\n    external: true\n"

func backupStack(t *testing.T, compose, settings string, withData bool) Stack {
	t.Helper()
	files := map[string]string{"compose.yaml": compose, settingsKey: settings}
	if withData {
		files["data/file.txt"] = "x"
	}
	return one(t, files)
}

func TestEffectiveBackupDefault(t *testing.T) {
	for _, tc := range []struct {
		name, compose string
		data          bool
		source        string
		paths, vols   []string
	}{
		{"data and volumes", volumesCompose, true, BackupDefault, []string{"data"}, []string{"cache", "db-data"}},
		{"only volumes", volumesCompose, false, BackupDefault, nil, []string{"cache", "db-data"}},
		{"only data", appCompose, true, BackupDefault, []string{"data"}, nil},
		{"neither", appCompose, false, BackupNone, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := EffectiveBackup(backupStack(t, tc.compose, "version: 1\n", tc.data), false)
			if p.Source != tc.source || p.DefaultData != tc.data && tc.source == BackupDefault {
				t.Fatalf("plan = %+v", p)
			}
			if tc.source == BackupNone {
				if p.Rules != nil {
					t.Fatalf("rules = %+v", p.Rules)
				}
				return
			}
			b := p.Rules
			if !slices.Equal(b.Paths, tc.paths) || !slices.Equal(b.Volumes, tc.vols) || b.Keep != 3 || b.MaxAgeDays != 0 {
				t.Fatalf("rules = %+v", b)
			}
		})
	}
}

func TestEffectiveBackupSwitches(t *testing.T) {
	off := "version: 1\nbackup:\n  enabled: false\n"
	// Only enabled is set: a valid section.
	s := backupStack(t, volumesCompose, off, true)
	if s.Err != nil || !s.Rules.BackupOff || s.Rules.Backup != nil {
		t.Fatalf("stack = %+v", s)
	}
	if p := EffectiveBackup(s, false); p.Source != BackupOffStack || p.Rules != nil {
		t.Fatalf("plan = %+v", p)
	}
	// A configured section is switched off as well, and keeps its content.
	s = backupStack(t, volumesCompose, off+"  paths: [data/db]\n", true)
	if p := EffectiveBackup(s, false); s.Err != nil || p.Source != BackupOffStack || s.Rules.Backup == nil {
		t.Fatalf("plan = %+v, err %v", p, s.Err)
	}
	// enabled: true alone keeps the default.
	s = backupStack(t, volumesCompose, "version: 1\nbackup:\n  enabled: true\n", true)
	if p := EffectiveBackup(s, false); s.Err != nil || p.Source != BackupDefault {
		t.Fatalf("plan = %+v, err %v", p, s.Err)
	}
}

func TestHostSwitchWinsAndRestoreIgnoresSwitches(t *testing.T) {
	off := "version: 1\nbackup:\n  enabled: false\n"
	s := backupStack(t, volumesCompose, "version: 1\nbackup:\n  enabled: true\n", true)
	if p := EffectiveBackup(s, true); p.Source != BackupOffHost || p.Rules != nil {
		t.Fatalf("plan = %+v", p)
	}
	s = backupStack(t, volumesCompose, off, true)
	if got := RestoreBackup(s); got == nil || !reflect.DeepEqual(got.Paths, []string{"data"}) {
		t.Fatalf("restore rules = %+v", got)
	}
	if p := ManualBackup(s); p.Source != BackupDefault {
		t.Fatalf("manual = %+v", p)
	}
}

func TestEffectiveBackupConfiguredIsUnchanged(t *testing.T) {
	s := backupStack(t, volumesCompose, "version: 1\nbackup:\n  paths: [data/db]\n", true)
	p := EffectiveBackup(s, false)
	if p.Source != BackupConfigured || p.Rules.Keep != 7 || !reflect.DeepEqual(p.Rules.Paths, []string{"data/db"}) || p.Rules.Volumes != nil {
		t.Fatalf("plan = %+v, rules %+v", p, p.Rules)
	}
	s = backupStack(t, volumesCompose, "version: 1\nbackup:\n  volumes: [db-data]\n  retention: {keep: 5}\n", false)
	if p := EffectiveBackup(s, false); p.Rules.Keep != 5 {
		t.Fatalf("rules = %+v", p.Rules)
	}
}

func TestEffectiveBackupWithoutSettingsAndEmptySection(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": volumesCompose, "data/a": "x"})
	if s.Rules != nil {
		t.Fatal("the stack has settings")
	}
	p := EffectiveBackup(s, false)
	if p.Source != BackupDefault || !p.DefaultData || !slices.Equal(p.Rules.Paths, []string{"data"}) ||
		!slices.Equal(p.Rules.Volumes, []string{"cache", "db-data"}) || p.Rules.Keep != 3 {
		t.Fatalf("plan = %+v", p)
	}
	if p := EffectiveBackup(s, true); p.Source != BackupOffHost {
		t.Fatalf("host off: %+v", p)
	}
	if r := RestoreBackup(s); r == nil || !slices.Equal(r.Paths, []string{"data"}) {
		t.Fatalf("restore rules = %+v", r)
	}
	if p := ManualBackup(s); p.Source != BackupDefault {
		t.Fatalf("manual = %+v", p)
	}
	if p := EffectiveBackup(one(t, map[string]string{"compose.yaml": appCompose}), false); p.Source != BackupNone {
		t.Fatalf("nothing to save: %+v", p)
	}
	for _, body := range []string{"version: 1\nbackup: {}\n", "version: 1\nbackup:\n  retention: {keep: 2}\n"} {
		if s := backupStack(t, volumesCompose, body, false); s.Err == nil || !strings.Contains(s.Err.Error(), "needs at least one of") {
			t.Fatalf("%q: err = %v", body, s.Err)
		}
	}
}

func TestDefaultDataMustBeADirectory(t *testing.T) {
	s := backupStack(t, appCompose, "version: 1\n", false)
	if err := os.WriteFile(filepath.Join(s.Dir, "data"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := EffectiveBackup(s, false); p.Source != BackupNone {
		t.Fatalf("plan = %+v", p)
	}
}

func TestSettingsRoundTripKeepsEnabledFalse(t *testing.T) {
	for _, body := range []string{"version: 1\nbackup:\n  enabled: false\n", "version: 1\nbackup:\n  enabled: false\n  paths: [data/db]\n"} {
		s := backupStack(t, appCompose, body, false)
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		set := s.Rules.Settings()
		if set.Backup == nil || set.Backup.Enabled == nil || *set.Backup.Enabled {
			t.Fatalf("%q: settings = %+v", body, set.Backup)
		}
	}
}
