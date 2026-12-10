package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

func TestResourceAlertSettingsSetNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{control.HostResourceAlertsSetCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	code, _, stderr := run(t, "host", "resource-alert-settings", "set", "--forecast=false")
	if code != 1 || !strings.Contains(stderr, "sudo") || svc.count(control.HostResourceAlertsSetCommand) != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestResourceAlertSettingsSetSendsOnlyTheGivenValues(t *testing.T) {
	useHostFixture(t, 1000)
	var got control.HostResourceAlertsSetArgs
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostResourceAlertsSetCommand: func(raw json.RawMessage) any {
		got = control.HostResourceAlertsSetArgs{}
		_ = json.Unmarshal(raw, &got)
		s := resourcealert.DefaultSettings()
		s.Memory.DurationSeconds = 1800
		return s
	}})
	code, stdout, stderr := run(t, "host", "resource-alert-settings", "set", "--disk-warning", "80", "--memory-duration", "30m", "--forecast=false", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !onlyDiskWarningAndMemoryDuration(got) {
		t.Fatalf("sent %+v", got)
	}
	if o := objectOf(t, stdout); o["memory_duration"] != "30m0s" || o["disk_critical"] != float64(95) || o["forecast"] != true {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestResourceAlertSettingsSetRefusesBadInputWithoutAsking(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{})
	for _, args := range [][]string{{}, {"--disk-duration", "soon"}, {"--load-duration", "-5m"}} {
		if code, _, _ := run(t, append([]string{"host", "resource-alert-settings", "set"}, args...)...); code == 0 {
			t.Fatalf("%v succeeded", args)
		}
	}
	if svc.count(control.HostResourceAlertsSetCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestResourceAlertSettingsShow(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostResourceAlertsSettingsCommand: func(json.RawMessage) any { return resourcealert.DefaultSettings() }})
	code, stdout, stderr := run(t, "host", "resource-alert-settings", "show", "--output", "json")
	o := objectOf(t, stdout)
	if code != 0 || o["disk_warning"] != float64(85) || o["load_warning"] != 1.5 || o["load_duration"] != "15m0s" || o["forecast_days"] != float64(7) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestResourceAlertsListsTheActiveSituations(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	startFakeHostService(t, fakeHandlers{control.HostResourceAlertsCommand: func(json.RawMessage) any {
		return control.HostResourceAlertsResult{Running: true, Active: []resourcealert.Alert{
			{Subject: resourcealert.Subject{Kind: resourcealert.KindDisk, Mount: "/srv"}, Level: resourcealert.LevelCritical, Since: at, Value: 96.5, Threshold: 95}}}
	}})
	code, stdout, stderr := run(t, "host", "resource-alerts", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"/srv"`) || !strings.Contains(stdout, `"critical"`) || !strings.Contains(stdout, "2026-01-02T03:04:05Z") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// onlyDiskWarningAndMemoryDuration is true when the arguments hold the disk warning 80, the memory duration of
// 1800 seconds, the forecast switched off and nothing else.
func onlyDiskWarningAndMemoryDuration(a control.HostResourceAlertsSetArgs) bool {
	disk := a.Disk != nil && a.Disk.Warning != nil && *a.Disk.Warning == 80 && a.Disk.Critical == nil && a.Disk.DurationSeconds == nil
	memory := a.Memory != nil && a.Memory.DurationSeconds != nil && *a.Memory.DurationSeconds == 1800
	forecast := a.ForecastEnabled != nil && !*a.ForecastEnabled && a.ForecastHorizonDays == nil
	return disk && memory && forecast && a.Inodes == nil && a.Load == nil
}
