package controlcli

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestHostsShowWhichBackupKeysAreKept(t *testing.T) {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	reading := func(k control.HostBackupKeys) control.HostEntry {
		return control.HostEntry{BackupKeys: control.HostReading[control.HostBackupKeys]{Available: true, Value: k}}
	}
	rows := hostsCollection([]control.HostEntry{{}, reading(control.HostBackupKeys{}), reading(control.HostBackupKeys{Kept: true}),
		reading(control.HostBackupKeys{Kept: true, Targets: []control.HostBackupKey{{Target: "disk", KeptAt: &at}}}),
		reading(control.HostBackupKeys{Kept: true, Targets: []control.HostBackupKey{{Target: "disk", KeptAt: &at}, {Target: "box"}, {Target: "nas"}}}),
	}).Rows
	for i, want := range []string{"not available", "off", "no target", "1 kept", "1 kept, 2 open (box, nas)"} {
		if rows[i]["backup_keys"] != want {
			t.Errorf("row %d: %q, want %q", i, rows[i]["backup_keys"], want)
		}
	}
}

func TestHostsShowTheAlertsOfAHostNewestFirstAndNoneWhenThereAreNone(t *testing.T) {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	rows := hostsCollection([]control.HostEntry{
		{Name: "a", Alerts: control.HostReading[[]control.StationAlert]{Available: true, Value: []control.StationAlert{
			{Time: at, Program: "demo", Service: "demo-app.service"}, {Time: at.Add(time.Hour), Program: "worker"}}}},
		{Name: "b", Alerts: control.HostReading[[]control.StationAlert]{Available: true}},
		{Name: "c"},
	}).Rows
	want := []string{"2030-03-04T06:06:07Z worker; 2030-03-04T05:06:07Z demo (demo-app.service)", "none", "not available"}
	for i, w := range want {
		if rows[i]["alerts"] != w {
			t.Errorf("row %d alerts = %q, want %q", i, rows[i]["alerts"], w)
		}
	}
}

func TestHostsShowTheLastBackupAndTheOpenUpdatesOfAHost(t *testing.T) {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	backup := func(b control.StationBackupResult) control.HostReading[control.StationBackupResult] {
		return control.HostReading[control.StationBackupResult]{Available: true, Value: b}
	}
	updates := func(u control.HostUpdatesResult) control.HostReading[control.HostUpdatesResult] {
		return control.HostReading[control.HostUpdatesResult]{Available: true, Value: u}
	}
	last := func(result string) *control.StationBackupLast {
		return &control.StationBackupLast{Finished: at, Result: result}
	}
	rows := hostsCollection([]control.HostEntry{
		{Name: "a", LastBackup: backup(control.StationBackupResult{}), OpenUpdates: updates(control.HostUpdatesResult{})},
		{Name: "b", LastBackup: backup(control.StationBackupResult{Enabled: true, Notice: control.BackupNoticeMissing}),
			OpenUpdates: updates(control.HostUpdatesResult{Supported: true})},
		{Name: "c", LastBackup: backup(control.StationBackupResult{Enabled: true, Last: last(control.StationBackupIncomplete)}),
			OpenUpdates: updates(control.HostUpdatesResult{Supported: true, Open: 5, Security: 2, RebootRequired: true})},
		{Name: "d", LastBackup: backup(control.StationBackupResult{Enabled: true, Notice: control.BackupNoticeStale, Last: last(control.StationBackupOK)})},
		{Name: "e"},
	}).Rows
	want := [][2]string{{"off", "unsupported"}, {"none yet", "0 open, 0 security"},
		{"2030-03-04T05:06:07Z incomplete", "5 open, 2 security, restart needed"}, {"2030-03-04T05:06:07Z ok too old", "not available"},
		{"not available", "not available"}}
	for i, w := range want {
		if rows[i]["last_backup"] != w[0] || rows[i]["open_updates"] != w[1] {
			t.Errorf("row %d = %q, %q, want %q", i, rows[i]["last_backup"], rows[i]["open_updates"], w)
		}
	}
}

func TestHostsShowAnOpenKeySwap(t *testing.T) {
	row := hostsCollection([]control.HostEntry{{Name: "203.0.113.7", State: control.HostReachable, KeySwapOpen: true}}).Rows[0]
	if row["key_swap"] != "open" {
		t.Fatalf("row = %+v", row)
	}
}
