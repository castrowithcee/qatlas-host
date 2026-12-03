package engine

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// diagDeployer adds the failure diagnosis to the fake deployer; it records a step and writes one line.
type diagDeployer struct{ *fakeDeployer }

func (d diagDeployer) Diagnose(ctx context.Context, st stacks.Stack, log *Log) Findings {
	_ = d.do(ctx, "diagnose", st)
	log.Printf("diagnosis of %s", st.Name)
	log.Printf("%s", "  \x1b[31mred\x00 text")
	return Findings{Containers: []ContainerFinding{{Service: "web", State: "exited", ExitCode: 3, Restarts: 1}}, More: 2}
}

func TestFailedRunDiagnosesBeforeItStops(t *testing.T) {
	r := rollbackRig(t, "web")
	r.cfg.Deployer = diagDeployer{r.dep}
	r.eng = r.start()
	r.dep.fail("check", errBoom)
	r.poll()
	wantSteps(t, r, "pull", "stop", "backup", "up", "check", "diagnose", "stop", "restore "+backupID, "up", "check")
	st := wantRolledBack(t, r, commit(1001))
	text := r.runLog(st)
	if a, b := strings.Index(text, "step rollback"), strings.Index(text, "diagnosis of web"); a < 0 || b < a {
		t.Fatalf("the diagnosis is not in the rollback step:\n%s", text)
	}
	if strings.ContainsAny(text, "\x1b\x00") {
		t.Fatalf("control characters reached the run log:\n%q", text)
	}
}

func TestRollbackOfAnObservedUpdateDiagnosesBeforeItStops(t *testing.T) {
	r := updateRig(t)
	r.cfg.Deployer = diagDeployer{r.dep}
	r.eng = r.start()
	r.update(step("1.0.0", "1.1.0"))
	r.resetSteps()
	r.clock.Advance(20 * time.Minute)
	if _, err := r.rollbackUpdate(commit(2001)); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, r, "has "+backupID, "diagnose", "stop", "restore "+backupID, "up", "check")
}

func TestDeployerWithoutDiagnosisRollsBackAsBefore(t *testing.T) {
	r := rollbackRig(t, "web")
	r.dep.fail("check", errBoom)
	r.poll()
	wantSteps(t, r, "pull", "stop", "backup", "up", "check", "stop", "restore "+backupID, "up", "check")
}

func TestRollbackEventCarriesTheFindings(t *testing.T) {
	r := rollbackRig(t, "web")
	r.cfg.Deployer = diagDeployer{r.dep}
	events := r.withEvents()
	r.dep.fail("check", errBoom)
	r.poll()
	ev := events()
	want := Findings{Containers: []ContainerFinding{{Service: "web", State: "exited", ExitCode: 3, Restarts: 1}}, More: 2}
	if len(ev) != 1 || ev[0].Kind != ResultRolledBack || !reflect.DeepEqual(ev[0].Findings, want) {
		t.Fatalf("events = %+v", ev)
	}
}
