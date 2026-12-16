package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func statsFixture() control.ContainerStatsResult {
	oldest := time.Date(2030, 3, 4, 10, 30, 0, 0, time.UTC)
	return control.ContainerStatsResult{Stack: "shop", From: time.Date(2030, 3, 4, 10, 0, 0, 0, time.UTC), To: time.Date(2030, 3, 11, 10, 0, 0, 0, time.UTC),
		Oldest: &oldest, UpperBound: true,
		Containers: []control.ContainerStats{
			{Service: "db", Name: "shop-db-1", Samples: 90, Memory: control.ResourceStats{Peak: 600, P95: 500}, CPU: control.ResourceStats{Peak: 250, P95: 100}, Pids: control.ResourceStats{Peak: 7, P95: 6}},
			{Service: "web", Name: "shop-web-1", Samples: 90, OOM: 2, OOMKills: 1, PidsRefused: 3, ThrottledPercent: ptr(12.5),
				Memory: control.ResourceStats{Peak: 2048, P95: 1024, Limit: ptr(4096.0), Utilization: ptr(50.0)},
				CPU:    control.ResourceStats{Peak: 80, P95: 40, Limit: ptr(100.0), Utilization: ptr(80.0)},
				Pids:   control.ResourceStats{Peak: 9, P95: 8, Limit: ptr(10.0), Utilization: ptr(90.0)}}},
		Total: &control.ContainerTotal{Memory: control.ResourceStats{Peak: 2648, P95: 1524}, CPU: control.ResourceStats{Peak: 330, P95: 140}, Pids: control.ResourceStats{Peak: 16, P95: 14}}}
}

func TestContainerStatsTextTable(t *testing.T) {
	var got control.ContainerStatsArgs
	startFakeService(t, fakeHandlers{control.ContainerStatsCommand: func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return statsFixture()
	}})
	code, stdout, stderr := run(t, "container", "stats", "shop")
	if code != 0 || got.Stack != "shop" || got.Seconds != 7*86400 {
		t.Fatalf("code %d, sent %+v, stderr %q", code, got, stderr)
	}
	for _, want := range []string{"shop-web-1", "2.0K", "4.0K", "50%", "80.0%", "limit reached 2, killed 1", "waited in 12.5% of periods", "refused 3", "(stack)", "2.6K", "330.0%"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	// A container without a limit shows dashes in limit and use.
	if f := strings.Fields(statsLine(stdout, "shop-db-1")); len(f) != 6 || f[2] != "600B" || f[3] != "500B" || f[4] != "-" || f[5] != "-" {
		t.Errorf("db line %q", f)
	}
	if !strings.Contains(stderr, "oldest value 2030-03-04 10:30:00") || !strings.Contains(stderr, "upper bound") {
		t.Errorf("stderr = %q", stderr)
	}
}

func statsLine(s, sub string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

func TestContainerStatsJSONHasTheRawValues(t *testing.T) {
	startFakeService(t, fakeHandlers{control.ContainerStatsCommand: func(json.RawMessage) any { return statsFixture() }})
	code, stdout, stderr := run(t, "container", "stats", "shop", "--since", "36h", "--output", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var got struct {
		Oldest     string `json:"oldest"`
		UpperBound bool   `json:"upper_bound"`
		Containers []struct {
			Name   string `json:"name"`
			Memory struct {
				Peak        float64  `json:"peak"`
				Limit       *float64 `json:"limit"`
				Utilization *float64 `json:"utilization"`
			} `json:"memory"`
		} `json:"containers"`
		Total struct {
			CPU struct {
				Peak float64 `json:"peak"`
			} `json:"cpu"`
		} `json:"total"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Oldest != "2030-03-04T10:30:00Z" || !got.UpperBound || len(got.Containers) != 2 || got.Containers[1].Memory.Peak != 2048 ||
		*got.Containers[1].Memory.Limit != 4096 || got.Containers[0].Memory.Limit != nil || got.Total.CPU.Peak != 330 {
		t.Fatalf("got %+v", got)
	}
}

func TestContainerStatsWithoutDataSaysWhy(t *testing.T) {
	startFakeService(t, fakeHandlers{control.ContainerStatsCommand: func(json.RawMessage) any {
		return control.ContainerStatsResult{Stack: "shop", Containers: []control.ContainerStats{}}
	}})
	code, stdout, stderr := run(t, "container", "stats", "shop")
	if code != 0 || !strings.Contains(stderr, "every minute") || !strings.Contains(stderr, "cgroup v2") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, _ := run(t, "container", "stats", "shop", "--output", "json"); code != 0 || !strings.Contains(stdout, `"stack":"shop"`) || strings.Contains(stdout, "total") {
		t.Fatalf("code %d, stdout %q", code, stdout)
	}
}

func TestContainerStatsRefusesABadPeriodOrStackWithoutAsking(t *testing.T) {
	svc := startFakeService(t, fakeHandlers{})
	for _, args := range [][]string{{}, {"shop", "--since", "soon"}, {"shop", "--since", "30m"}, {"shop", "--since", "1826d"}, {"shop", "--since", "0d"}} {
		if code, _, _ := run(t, append([]string{"container", "stats"}, args...)...); code == 0 {
			t.Fatalf("%v succeeded", args)
		}
	}
	if svc.count(control.ContainerStatsCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestContainerStatsOfAnUnknownStackFails(t *testing.T) {
	startFakeService(t, fakeHandlers{control.ContainerStatsCommand: func(json.RawMessage) any { return control.NewError(control.CodeNoSuchStack, "no such stack") }})
	if code, _, stderr := run(t, "container", "stats", "nope"); code == 0 || !strings.Contains(stderr, "stack list") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}
