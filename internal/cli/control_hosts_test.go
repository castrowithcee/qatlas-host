package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

func exampleHosts() control.HostsResult {
	at := time.Date(2030, 3, 4, 5, 6, 7, 0, time.UTC)
	cpu := 12.5
	return control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{
		{Name: "198.51.100.7", State: control.HostReachable, CheckedAt: &at,
			Version: control.HostReading[string]{Available: true, Value: "1.2.3"},
			Usage: control.HostReading[control.HostUsageResult]{Available: true, Value: usage.Usage{CPUPercent: &cpu,
				Memory:      &usage.Memory{TotalBytes: 100, UsedBytes: 40},
				Filesystems: []usage.Filesystem{{Mount: "/", TotalBytes: 200, UsedBytes: 50}}}}},
		{Name: "198.51.100.8:2222", State: control.HostUnreachable, Reason: "host-key", CheckedAt: &at},
		{Name: "198.51.100.9", State: control.HostNotChecked},
	}}
}

func TestControlHostsShowsStateAndLoadAndGaps(t *testing.T) {
	useHostFixture(t, 1000)
	svc := startFakeHostService(t, fakeHandlers{control.HostsCommand: func(json.RawMessage) any { return exampleHosts() }})
	code, stdout, stderr := run(t, "control", "hosts", "--refresh")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"198.51.100.7", "reachable", "1.2.3", "12%", "40%", "25%", "2030-03-04T05:06:07Z", "not available",
		"198.51.100.8:2222", "unreachable", "the host key is not the one of the pairing", "not checked yet", "never"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q: %s", want, stdout)
		}
	}
	if got := string(lastRequest(t, svc, control.HostsCommand).Args); !strings.Contains(got, `"refresh":true`) {
		t.Fatalf("args = %s", got)
	}
}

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

func TestControlHostsJSON(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeHostService(t, fakeHandlers{control.HostsCommand: func(json.RawMessage) any { return exampleHosts() }})
	code, stdout, stderr := run(t, "control", "hosts", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("rows %v, %v: %s", rows, err, stdout)
	}
	if rows[0]["state"] != "reachable" || rows[0]["alerts"] != "not available" || rows[1]["state"] != "unreachable" || rows[1]["reason"] == "" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestControlHostsWithTheAreaOffNamesTheSwitch(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeHostService(t, fakeHandlers{control.HostsCommand: func(json.RawMessage) any { return control.HostsResult{} }})
	code, stdout, _ := run(t, "control", "hosts")
	if code != 0 || !strings.Contains(stdout, "sudo qhost area on control") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
	code, stdout, _ = run(t, "control", "hosts", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"off"`) || !strings.Contains(stdout, "sudo qhost area on control") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestControlHostsWithoutTheHostService(t *testing.T) {
	useHostFixture(t, 1000)
	useHostEndpoint(t, channeltest.Endpoint(t))
	code, _, stderr := run(t, "control", "hosts")
	if code != ExitServiceNotRunning || !strings.Contains(stderr, "the host service is not running") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestControlHostsIsForAdministrators(t *testing.T) {
	useHostFixture(t, 1001)
	code, _, stderr := run(t, "control", "hosts")
	if code != 1 || !strings.Contains(stderr, "reserved for administrators") {
		t.Fatalf("code %d, stderr %q", code, stderr)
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
