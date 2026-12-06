package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

func exampleUsage() control.HostUsageResult {
	cpu, up, gpuPct := 12.345, int64(90), 55.55
	return usage.Usage{
		CPUPercent: &cpu, Cores: 4, Load: &usage.Load{One: 0.5, Five: 1, Fifteen: 1.5}, UptimeSeconds: &up,
		Memory:      &usage.Memory{TotalBytes: 100, UsedBytes: 60, AvailableBytes: 40},
		Network:     &usage.Network{ReceivedBytesPerSecond: 1500.4, SentBytesPerSecond: 20},
		GPUs:        []usage.GPU{{Name: "Demo GPU", UtilizationPercent: &gpuPct, Memory: &usage.Memory{TotalBytes: 800, UsedBytes: 200, AvailableBytes: 600}}, {Name: "Demo iGPU"}},
		Filesystems: []usage.Filesystem{{Mount: "/", Device: "/dev/demo1", Type: "ext4", TotalBytes: 1000, UsedBytes: 600, FreeBytes: 300}},
	}
}

func TestHostUsagePrintsJSONAndText(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	svc := startFakeHostService(t, fakeHandlers{control.HostUsageCommand: func(json.RawMessage) any { return exampleUsage() }})
	code, out, errOut := run(t, "host", "usage", "--output", "json")
	got := objectOf(t, out)
	if code != 0 || got["cpu_percent"] != 12.3 || got["cores"] != 4.0 || got["load_15"] != 1.5 || got["memory_used_bytes"] != 60.0 ||
		got["filesystem.1.mount"] != "/" || got["filesystem.1.free_bytes"] != 300.0 || got["uptime_seconds"] != 90.0 {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
	if _, has := got["swap_total_bytes"]; has {
		t.Errorf("swap is not provided but shown: %v", got)
	}
	code, out, errOut = run(t, "host", "usage", "--output", "table")
	if code != 0 || !strings.Contains(out, "/dev/demo1") || svc.count(control.HostUsageCommand) != 2 {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
}

func TestHostUsagePrintsNetworkAndGPUs(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.HostUsageCommand: func(json.RawMessage) any { return exampleUsage() }})
	code, out, errOut := run(t, "host", "usage", "--output", "json")
	got := objectOf(t, out)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if got["network_received_bytes_per_second"] != 1500.0 || got["network_sent_bytes_per_second"] != 20.0 || got["gpu.1.name"] != "Demo GPU" ||
		got["gpu.1.utilization_percent"] != 55.6 || got["gpu.1.memory_total_bytes"] != 800.0 || got["gpu.1.memory_used_bytes"] != 200.0 || got["gpu.2.name"] != "Demo iGPU" {
		t.Fatalf("network and GPUs missing: %v", got)
	}
	if _, has := got["gpu.2.utilization_percent"]; has {
		t.Errorf("a value the GPU does not report is shown: %v", got)
	}
}

func TestHostUsageNeedsAnAdministrator(t *testing.T) {
	useHostFixture(t, 1001)
	if code, _, errOut := run(t, "host", "usage"); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}
