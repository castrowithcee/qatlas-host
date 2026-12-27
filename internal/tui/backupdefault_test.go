package tui

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// defaultBackupBackend has a stack without a backup section whose service reports the effective default.
func defaultBackupBackend() *fakeBackend {
	b := settingsBackend()
	b.stacks.Stacks[0].Volumes = []string{"app-data", "db-data"}
	b.stackBackup = map[string]*control.BackupOrigin{"demo-stack": {Source: control.BackupSourceDefault,
		Paths: []string{"data"}, Volumes: []string{"app-data"}, Keep: 3}}
	return b
}

// switchedOffBackupBackend has a stack whose section holds nothing but the switch.
func switchedOffBackupBackend() *fakeBackend {
	b := settingsBackend()
	b.stacks.Stacks[0].Volumes = []string{"app-data"}
	off := false
	b.stackSettings = map[string]control.StackSettings{"demo-stack": {Version: 1, Backup: &control.StackBackupSettings{Enabled: &off}}}
	b.stackBackup = map[string]*control.BackupOrigin{"demo-stack": {Source: control.BackupSourceOffStack}}
	return b
}

func TestBackupFormStartsFromTheEffectiveDefaultAndSavesItAsOwn(t *testing.T) {
	b := defaultBackupBackend()
	m := newSettingsModel(t, b)
	send(m, toBackupForm...)
	contains(t, m, "Default backup: data directories: data, volumes: app-data, keep the newest 3", "[x] app-data", "[ ] db-data")
	send(m, "ctrl+s", "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
	want := &control.StackBackupSettings{Paths: []string{"data"}, Volumes: []string{"app-data"}, Retention: &control.StackRetentionSettings{Keep: 3}}
	if got := b.settingsSets[0].Settings.Backup; !reflect.DeepEqual(got, want) {
		t.Fatalf("saved %+v, want %+v", got, want)
	}
}

func TestBackupSwitchOffWithoutListsSavesOnlyTheSwitch(t *testing.T) {
	b := settingsBackend()
	m := newSettingsModel(t, b)
	send(m, toBackupForm...)
	send(m, "pick:next", "ctrl+s") // the switch is the first field: on to off
	contains(t, m, "backup.enabled")
	send(m, "y")
	off := false
	want := &control.StackBackupSettings{Enabled: &off}
	if len(b.settingsSets) != 1 || !reflect.DeepEqual(b.settingsSets[0].Settings.Backup, want) {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestBackupSwitchOnWithAListLeavesTheSwitchOut(t *testing.T) {
	b := switchedOffBackupBackend()
	m := newSettingsModel(t, b)
	send(m, toBackupForm...)
	contains(t, m, "off")
	send(m, "pick:prev", "down", "enter", "n")
	send(m, typed("data")...)
	send(m, "ctrl+s", "esc", "ctrl+s", "y")
	want := &control.StackBackupSettings{Paths: []string{"data"}, Retention: &control.StackRetentionSettings{Keep: defaultKeep}}
	if len(b.settingsSets) != 1 || !reflect.DeepEqual(b.settingsSets[0].Settings.Backup, want) {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestBackupSetUpFollowsTheEffectiveBackup(t *testing.T) {
	off := false
	for name, tt := range map[string]struct {
		res  control.StackSettingsResult
		want bool
	}{
		"older service without section": {control.StackSettingsResult{}, false},
		"older service with section":    {control.StackSettingsResult{Settings: &control.StackSettings{Backup: &control.StackBackupSettings{}}}, true},
		"configured":                    {control.StackSettingsResult{Backup: &control.BackupOrigin{Source: control.BackupSourceConfigured}}, true},
		"default":                       {control.StackSettingsResult{Backup: &control.BackupOrigin{Source: control.BackupSourceDefault}}, true},
		"off for the stack":             {control.StackSettingsResult{Settings: &control.StackSettings{Backup: &control.StackBackupSettings{Enabled: &off}}, Backup: &control.BackupOrigin{Source: control.BackupSourceOffStack}}, false},
		"none":                          {control.StackSettingsResult{Backup: &control.BackupOrigin{Source: control.BackupSourceNone}}, false},
	} {
		if got := backupSetUp(tt.res); got != tt.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestDetailShowsWhereTheBackupComesFrom(t *testing.T) {
	for source, want := range map[string]string{
		control.BackupSourceDefault:    "Default: data directories: data",
		control.BackupSourceOffStack:   "Switched off for this stack.",
		control.BackupSourceOffHost:    "Switched off for the whole host.",
		control.BackupSourceNone:       "No backup: the stack has no data/ folder",
		control.BackupSourceConfigured: "Set for this stack: data directories: data",
	} {
		b := settingsBackend()
		b.stackBackup = map[string]*control.BackupOrigin{"demo-stack": {Source: source, Paths: []string{"data"}, Keep: 3}}
		m := newTestModel(t, i18n.English, b, wideWidth, 120)
		send(m, toDetail...)
		containsFlat(t, m, want)
	}
}
