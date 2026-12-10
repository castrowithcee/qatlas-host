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
