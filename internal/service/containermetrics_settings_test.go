package service_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

func metricsHarness(t *testing.T) (*harness, *peers) {
	t.Helper()
	p := &peers{}
	h := newHarness(t)
	h.run(nil, withPeers(t, p, &atomic.Pointer[control.Registry]{}), func(*service.Config) {})
	return h, p
}

const day = int64(24 * 3600)

func TestContainerMetricsSettingsShowTheDefaultAndFollowAChangeAtOnce(t *testing.T) {
	h, _ := metricsHarness(t)
	var res control.ContainerMetricsSettings
	if err := h.call(control.ContainerMetricsSettingsCommand, nil, &res); err != nil || res.HourSeconds != 90*day {
		t.Fatalf("show = %+v, %v", res, err)
	}
	if err := h.call(control.ContainerMetricsSetCommand, control.ContainerMetricsSetArgs{HourSeconds: 200 * day}, &res); err != nil || res.HourSeconds != 200*day {
		t.Fatalf("set = %+v, %v", res, err)
	}
	if err := h.call(control.ContainerMetricsSettingsCommand, nil, &res); err != nil || res.HourSeconds != 200*day {
		t.Fatalf("show = %+v, %v", res, err)
	}
	if got, err := containermetrics.NewSettings(h.state).Read(); err != nil || got.Hours() != float64(200*24) {
		t.Fatalf("stored = %v, %v", got, err)
	}
	// The running database uses it without a restart: the longest retention is the hourly one.
	f := &storageFixture{h: h, p: &peers{}}
	if got := f.overview(t)[runtimedb.File].Retention.Seconds; got != 200*day {
		t.Fatalf("retention of the runtime data = %d", got)
	}
}

func TestContainerMetricsSetRefusesValuesOutOfBounds(t *testing.T) {
	h, _ := metricsHarness(t)
	for _, v := range []int64{0, -1, 6 * day, 1826 * day} {
		wantCode(t, h.call(control.ContainerMetricsSetCommand, control.ContainerMetricsSetArgs{HourSeconds: v}, nil), control.CodeBadRequest)
	}
	wantCode(t, h.call(control.ContainerMetricsSetCommand, map[string]int{"days": 9}, nil), control.CodeBadRequest)
	if _, err := os.Stat(filepath.Join(h.state, containermetrics.SettingsFile)); !os.IsNotExist(err) {
		t.Fatalf("a refused value was stored: %v", err)
	}
}

func TestContainerMetricsSettingsNameAFileThatCannotBeUsedAndLeaveIt(t *testing.T) {
	h, _ := metricsHarness(t)
	path := filepath.Join(h.state, containermetrics.SettingsFile)
	if err := os.WriteFile(path, []byte(`{"schema":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{h.call(control.ContainerMetricsSettingsCommand, nil, nil),
		h.call(control.ContainerMetricsSetCommand, control.ContainerMetricsSetArgs{HourSeconds: 30 * day}, nil)} {
		wantCode(t, err, control.CodeInternal)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("the answer does not name the file: %v", err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != `{"schema":1,` {
		t.Fatalf("the file changed: %s", got)
	}
}

func TestContainerMetricsChangeNeedsRootAndShowDoesNot(t *testing.T) {
	h, p := metricsHarness(t)
	p.as(exampleAdmin)
	if err := h.call(control.ContainerMetricsSettingsCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, h.call(control.ContainerMetricsSetCommand, control.ContainerMetricsSetArgs{HourSeconds: 30 * day}, nil), control.CodeNotRoot)
}
