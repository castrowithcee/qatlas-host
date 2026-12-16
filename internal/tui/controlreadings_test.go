package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestControlReadingTexts(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), wideWidth, 20)
	fin := at(28, 3, 5)
	for name, tc := range map[string]struct {
		b    control.StationBackupResult
		want string
	}{
		"off":        {control.StationBackupResult{}, "off"},
		"none":       {control.StationBackupResult{Enabled: true}, "none yet"},
		"failed":     {control.StationBackupResult{Enabled: true, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupFailed}}, "2026-10-28 failed"},
		"incomplete": {control.StationBackupResult{Enabled: true, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupIncomplete}}, "2026-10-28 incomplete"},
		"stale":      {control.StationBackupResult{Enabled: true, Notice: control.BackupNoticeStale, Last: &control.StationBackupLast{Finished: fin, Result: control.StationBackupOK}}, "2026-10-28 ok, too old"},
	} {
		if got := m.backupText(tc.b, "2006-01-02"); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	for want, u := range map[string]control.HostUpdatesResult{
		"unsupported": {},
		"0":           {Supported: true},
		"3":           {Supported: true, Open: 3},
		"3, restart":  {Supported: true, Open: 3, RebootRequired: true},
	} {
		if got := m.updatesText(u); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestControlOlderHostShowsBackupAndUpdatesNotAvailable(t *testing.T) {
	h := demoHosts()
	h.res.Hosts[0].LastBackup, h.res.Hosts[0].OpenUpdates = control.HostReading[control.StationBackupResult]{}, control.HostReading[control.HostUpdatesResult]{}
	m := controlModel(t, i18n.English, h, wideWidth, 20)
	if c := m.ctl.byID; len(c) == 0 {
		t.Fatal("no hosts")
	}
	if m.backupCell(h.res.Hosts[0]) != "not available" || m.updatesCell(h.res.Hosts[0]) != "not available" {
		t.Fatal("an older host is not shown as not available")
	}
}
