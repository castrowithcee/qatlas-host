package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestUsageHistorySettingsSetNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{control.HostUsageHistorySetCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	code, _, stderr := run(t, "host", "usage-history-settings", "set", "--enabled=false")
	if code != 1 || !strings.Contains(stderr, "sudo") || svc.count(control.HostUsageHistorySetCommand) != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestUsageHistorySettingsSetSendsOnlyTheGivenValues(t *testing.T) {
	useHostFixture(t, 1000)
	var got control.HostUsageHistorySetArgs
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostUsageHistorySetCommand: func(raw json.RawMessage) any {
		got = control.HostUsageHistorySetArgs{}
		_ = json.Unmarshal(raw, &got)
		return control.HostUsageHistorySettings{Enabled: false, RawSeconds: 36 * 3600, MinuteSeconds: 7 * 86400, HourSeconds: 1825 * 86400}
	}})
	code, stdout, stderr := run(t, "host", "usage-history-settings", "set", "--enabled=false", "--raw", "36h", "--hours", "1825d", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got.Enabled == nil || *got.Enabled || got.RawSeconds == nil || *got.RawSeconds != 36*3600 ||
		got.MinuteSeconds != nil || got.HourSeconds == nil || *got.HourSeconds != 1825*86400 {
		t.Fatalf("sent %+v", got)
	}
	if o := objectOf(t, stdout); o["raw"] != "36h0m0s" || o["hours"] != "1825d" || o["enabled"] != false {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestUsageHistorySettingsSetRefusesBadInputWithoutAsking(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{})
	for _, args := range [][]string{{}, {"--raw", "soon"}, {"--minutes", "0d"}, {"--hours", "-3d"}} {
		if code, _, _ := run(t, append([]string{"host", "usage-history-settings", "set"}, args...)...); code == 0 {
			t.Fatalf("%v succeeded", args)
		}
	}
	if svc.count(control.HostUsageHistorySetCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestUsageHistorySettingsShow(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostUsageHistorySettingsCommand: func(json.RawMessage) any {
		return control.HostUsageHistorySettings{Enabled: true, RawSeconds: 86400, MinuteSeconds: 7 * 86400, HourSeconds: 365 * 86400}
	}})
	code, stdout, stderr := run(t, "host", "usage-history-settings", "show", "--output", "json")
	o := objectOf(t, stdout)
	if code != 0 || o["enabled"] != true || o["raw"] != "1d" || o["minutes"] != "7d" || o["hours"] != "365d" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
