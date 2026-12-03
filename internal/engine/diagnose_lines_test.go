package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// lineDeployer returns the last log lines of a container, as a Diagnose of the compose package does.
type lineDeployer struct{ *fakeDeployer }

func (d lineDeployer) Diagnose(_ context.Context, _ stacks.Stack, _ *Log) Findings {
	lines := make([]string, 0, 14)
	for i := 1; i <= 13; i++ {
		lines = append(lines, "line "+string(rune('a'+i-1)))
	}
	lines = append(lines, "token=run-secret-value-1234 \x1b[31mred\x00")
	return Findings{Containers: []ContainerFinding{{Service: "web", State: "exited", Lines: lines}}}
}

func TestRollbackEventCarriesTheLastTenLinesRedactedAndPrintable(t *testing.T) {
	r := rollbackRig(t, "web")
	r.redac.Add("run-secret-value-1234")
	r.cfg.Deployer = lineDeployer{r.dep}
	events := r.withEvents()
	r.dep.fail("check", errBoom)
	r.poll()
	ev := events()
	if len(ev) != 1 || len(ev[0].Findings.Containers) != 1 {
		t.Fatalf("events = %+v", ev)
	}
	got := ev[0].Findings.Containers[0].Lines
	if len(got) != MaxFindingLines || got[0] != "line e" {
		t.Fatalf("lines = %q", got)
	}
	last := got[len(got)-1]
	if strings.Contains(last, "run-secret-value-1234") || strings.ContainsAny(last, "\x1b\x00") || !strings.HasPrefix(last, "token=") {
		t.Fatalf("last line = %q", last)
	}
}
