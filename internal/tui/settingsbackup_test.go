package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// The Backups page of Settings: the switch of the host for the automatic backups.
var toHostBackups = keys("go:settings", "up", "right", "right", "right", "right", "right", "right", "down")

const hostBackupsFile = "/etc/qhost-deploy/backup.json"

var (
	hostBackupsOnInfo  = HostBackupInfo{File: hostBackupsFile}
	hostBackupsOffInfo = HostBackupInfo{Off: true, File: hostBackupsFile}
	hostBackupsBadInfo = HostBackupInfo{File: hostBackupsFile, Problem: "the host backup file cannot be used: " + hostBackupsFile + " is malformed"}
)

func hostBackupBackend(info HostBackupInfo) func() *fakeBackend {
	return func() *fakeBackend {
		b := settingsBackend()
		b.setHostBackup(info)
		return b
	}
}

func TestBackupsPageShowsTheSwitchOfTheHost(t *testing.T) {
	for _, tt := range []struct {
		name string
		info HostBackupInfo
		want []string
		not  []string
	}{
		{"on", hostBackupsOnInfo, []string{"Backups", "Before a run that changes a stack", "switch off"}, []string{"switch on", "not usable"}},
		{"off", hostBackupsOffInfo, []string{"off for all stacks", "only the commit", "switch on"}, []string{"switch off"}},
		{"unusable", hostBackupsBadInfo, []string{"file not usable", "is malformed", "left as it is"}, []string{"switch off", "switch on"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, hostBackupBackend(tt.info)(), 160, 24)
			send(m, toHostBackups...)
			if m.set.page != pageBackups {
				t.Fatalf("page %q", m.set.page)
			}
			contains(t, m, tt.want...)
			for _, n := range tt.not {
				if strings.Contains(m.render(), n) {
					t.Fatalf("the screen shows %q:\n%s", n, m.render())
				}
			}
		})
	}
}

func TestBackupsSwitchAsRootCallsTheServiceAfterY(t *testing.T) {
	for _, tt := range []struct {
		name  string
		info  HostBackupInfo
		ask   string
		call  string
		done  string
		state string
	}{
		{"off", hostBackupsOnInfo, "Switch the backups of all stacks on this host off?", "hostbackupset:off", "Backups on this host are switched off.", "off for all stacks"},
		{"on", hostBackupsOffInfo, "Switch the backups of all stacks on this host on again?", "hostbackupset:on", "Backups on this host are switched on.", "Before a run"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := hostBackupBackend(tt.info)()
			m := newTestModel(t, i18n.English, b, wideWidth, 24)
			send(m, toHostBackups...)
			send(m, "e")
			contains(t, m, tt.ask)
			if got := b.actions(); len(got) != 0 {
				t.Fatalf("the service was called before y: %v", got)
			}
			send(m, "y")
			if got := b.actions(); !slices.Equal(got, []string{tt.call}) {
				t.Fatalf("calls %v", got)
			}
			contains(t, m, tt.done, tt.state)
		})
	}
}

func TestBackupsSwitchOffNamesWhatNoLongerHappens(t *testing.T) {
	m := newTestModel(t, i18n.English, hostBackupBackend(hostBackupsOnInfo)(), wideWidth, 24)
	send(m, toHostBackups...)
	send(m, "e")
	contains(t, m, "no run of any stack on this host is saved first", "rollback takes back only the commit")
}

func TestBackupsSwitchWithoutRootShowsTheCommandAndRunsItAfterY(t *testing.T) {
	for _, tt := range []struct {
		name   string
		info   HostBackupInfo
		args   []string
		report string
		done   string
	}{
		{"off", hostBackupsOnInfo, []string{"stack", "backup", "host", "off", "--output", "json"},
			`{"host_backups":"off","file":"` + hostBackupsFile + `"}`, "Backups on this host are switched off."},
		{"on", hostBackupsOffInfo, []string{"stack", "backup", "host", "on", "--output", "json"},
			`{"host_backups":"on","file":"` + hostBackupsFile + `"}`, "Backups on this host are switched on."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := hostBackupBackend(tt.info)()
			m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 30)
			f.report = tt.report
			send(m, toHostBackups...)
			send(m, "e")
			showsCommand(t, m, tt.args)
			if len(f.reqs) != 0 {
				t.Fatalf("sudo ran before the answer: %+v", f.reqs)
			}
			send(m, "y")
			if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], tt.args) {
				t.Fatalf("commands %v", got)
			}
			if len(b.actions()) != 0 {
				t.Fatalf("the service was called directly: %v", b.actions())
			}
			contains(t, m, tt.done)
		})
	}
}

func TestBackupsSwitchWithoutRootFailureIsShown(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, hostBackupBackend(hostBackupsOnInfo)(), wideWidth, 30)
	f.report = `{}`
	send(m, toHostBackups...)
	send(m, "e", "y")
	if m.failure == "" {
		t.Fatal("no failure shown")
	}
}

func TestBackupsUnusableFileOffersNoSwitch(t *testing.T) {
	b := hostBackupBackend(hostBackupsBadInfo)()
	m := newTestModel(t, i18n.English, b, wideWidth, 24)
	send(m, toHostBackups...)
	send(m, "e")
	if m.modal != nil || len(b.actions()) != 0 {
		t.Fatalf("the key opened a question or wrote: %v", b.actions())
	}
}

func TestBackupsRefusedWriteIsShownAndKeepsTheFile(t *testing.T) {
	b := hostBackupBackend(hostBackupsOnInfo)()
	b.errs = map[string]error{"hostbackupset:off": errors.New("the host's backup switch was not changed")}
	m := newTestModel(t, i18n.English, b, wideWidth, 24)
	send(m, toHostBackups...)
	send(m, "e", "y")
	if m.failure == "" {
		t.Fatal("no failure shown")
	}
	contains(t, m, "switch off")
}

func TestGoldenSettingsBackupsOn(t *testing.T) {
	goldenScreens(t, "settings.backups.on", settingsRows, hostBackupBackend(hostBackupsOnInfo), toHostBackups...)
}

func TestGoldenSettingsBackupsOff(t *testing.T) {
	goldenScreens(t, "settings.backups.off", settingsRows, hostBackupBackend(hostBackupsOffInfo), toHostBackups...)
}

func TestGoldenSettingsBackupsUnusable(t *testing.T) {
	goldenScreens(t, "settings.backups.unusable", settingsRows, hostBackupBackend(hostBackupsBadInfo), toHostBackups...)
}

func TestGoldenSettingsBackupsSwitchOffQuestion(t *testing.T) {
	goldenScreens(t, "settings.backups.confirm.off", settingsRows, hostBackupBackend(hostBackupsOnInfo), seq(toHostBackups, keys("e"))...)
}

func TestGoldenSettingsBackupsSwitchOnQuestion(t *testing.T) {
	goldenScreens(t, "settings.backups.confirm.on", settingsRows, hostBackupBackend(hostBackupsOffInfo), seq(toHostBackups, keys("e"))...)
}
