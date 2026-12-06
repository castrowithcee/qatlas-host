package usage

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
)

func TestSetMetricsTakesOnlyAvailableValues(t *testing.T) {
	u := Usage{Cores: 2}
	u.SetMetrics(hostmetrics.Snapshot{GPUs: []hostmetrics.GPU{
		{Name: "Demo GPU", Utilization: hostmetrics.Load{Percent: 40, Available: true}, Memory: hostmetrics.Usage{Used: 30, Total: 100, Available: true}},
		{Name: "Demo iGPU"},
	}})
	if u.Network != nil || u.Cores != 2 || len(u.GPUs) != 2 {
		t.Fatalf("usage = %+v", u)
	}
	if g := u.GPUs[0]; *g.UtilizationPercent != 40 || *g.Memory != (Memory{TotalBytes: 100, UsedBytes: 30, AvailableBytes: 70}) {
		t.Fatalf("gpu = %+v", g)
	}
	if g := u.GPUs[1]; g.UtilizationPercent != nil || g.Memory != nil {
		t.Fatalf("gpu = %+v", g)
	}
	u.SetMetrics(hostmetrics.Snapshot{Network: hostmetrics.Network{ReceivedPerSecond: 5, SentPerSecond: 6, Available: true}})
	if u.Network == nil || u.Network.SentBytesPerSecond != 6 || u.GPUs != nil {
		t.Fatalf("usage = %+v", u)
	}
}
