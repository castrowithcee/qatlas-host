package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestContainerMetricsSettingsShow(t *testing.T) {
	startFakeService(t, fakeHandlers{control.ContainerMetricsSettingsCommand: func(json.RawMessage) any {
		return control.ContainerMetricsSettings{HourSeconds: 90 * 86400}
	}})
	code, stdout, stderr := run(t, "container", "metrics-settings", "show", "--output", "json")
	o := objectOf(t, stdout)
	if code != 0 || o["hours"] != "90d" || o["raw"] != "48h" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestContainerMetricsSettingsSetSendsTheSeconds(t *testing.T) {
	var got control.ContainerMetricsSetArgs
	startFakeService(t, fakeHandlers{control.ContainerMetricsSetCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.ContainerMetricsSettings{HourSeconds: got.HourSeconds}
	}})
	code, stdout, stderr := run(t, "container", "metrics-settings", "set", "--hours", "180d", "--output", "json")
	if code != 0 || got.HourSeconds != 180*86400 || objectOf(t, stdout)["hours"] != "180d" {
		t.Fatalf("code %d, sent %+v, stdout %q, stderr %q", code, got, stdout, stderr)
	}
}

func TestContainerMetricsSettingsSetRefusesBadInputWithoutAsking(t *testing.T) {
	svc := startFakeService(t, fakeHandlers{})
	for _, args := range [][]string{{}, {"--hours", "soon"}, {"--hours", "0d"}, {"--hours", "-3d"}} {
		if code, _, _ := run(t, append([]string{"container", "metrics-settings", "set"}, args...)...); code == 0 {
			t.Fatalf("%v succeeded", args)
		}
	}
	if svc.count(control.ContainerMetricsSetCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestContainerMetricsSettingsSetNeedsRoot(t *testing.T) {
	svc := startFakeService(t, fakeHandlers{control.ContainerMetricsSetCommand: func(json.RawMessage) any { return control.ErrNotRoot() }})
	code, _, stderr := run(t, "container", "metrics-settings", "set", "--hours", "30d")
	if code != 1 || !strings.Contains(stderr, "sudo") || svc.count(control.ContainerMetricsSetCommand) != 1 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestContainerMetricsSettingsTakeTheEngineFlag(t *testing.T) {
	var got control.ContainerMetricsSetArgs
	svc := startFakeService(t, fakeHandlers{control.ContainerMetricsSetCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.ContainerMetricsSettings{HourSeconds: got.HourSeconds}
	}, control.ContainerMetricsSettingsCommand: func(json.RawMessage) any { return control.ContainerMetricsSettings{HourSeconds: 86400 * 7} }})
	if code, _, stderr := run(t, "container", "metrics-settings", "set", "--hours", "30d", "--engine", "system"); code != 0 || got.HourSeconds != 30*86400 {
		t.Fatalf("set: code %d, sent %+v, stderr %q", code, got, stderr)
	}
	if code, _, stderr := run(t, "container", "metrics-settings", "show", "--engine", "system"); code != 0 {
		t.Fatalf("show: code %d, stderr %q", code, stderr)
	}
	if code, _, _ := run(t, "container", "metrics-settings", "show", "--engine", "bogus"); code == 0 || svc.count(control.ContainerMetricsSettingsCommand) != 1 {
		t.Fatalf("an unknown engine was accepted")
	}
}
