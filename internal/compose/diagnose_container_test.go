package compose

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func diagnoseOne(t *testing.T, r *diagRunner, id string) (engine.ContainerFinding, error) {
	t.Helper()
	d, _ := newDeployer(&fakeRunner{})
	d.Exec.Runner = r
	d.Exec.SysRoot = t.TempDir()
	f, err := d.DiagnoseContainer(context.Background(), id, "")
	f.Resources = nil // see TestAFailedContainerIsCheckedForItsLimitsAndFullFileSystems
	return f, err
}

func TestAFailedContainerIsDiagnosedWithStateProbesAndLastLines(t *testing.T) {
	var logs []string
	for i := range 14 {
		logs = append(logs, fmt.Sprintf("line %d", i))
	}
	r := &diagRunner{logs: map[string]string{idWeb: strings.Join(logs, "\n") + "\n"}, state: map[string]string{
		idWeb: `{"state":"running","exit":0,"oom":false,"restarts":7,"health":"unhealthy","probes":[` +
			`{"ExitCode":0,"Output":"fine"},{"ExitCode":1,"Output":"a"},{"ExitCode":1,"Output":"b"},{"ExitCode":-1,"Output":"cannot fork\n"}]}`}}
	got, err := diagnoseOne(t, r, idWeb)
	want := engine.ContainerFinding{State: "running", Health: "unhealthy", Restarts: 7, Lines: logs[4:],
		Probes: []engine.HealthProbe{{ExitCode: 1, Output: "a"}, {ExitCode: 1, Output: "b"}, {ExitCode: -1, Output: "cannot fork\n"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("finding = %+v, %v", got, err)
	}
}

func TestAContainerWithoutHealthcheckOrLogHasOnlyItsState(t *testing.T) {
	r := &diagRunner{state: map[string]string{idDB: `{"state":"exited","exit":137,"oom":true,"restarts":2,"health":"","probes":[]}`}}
	got, err := diagnoseOne(t, r, idDB)
	if want := (engine.ContainerFinding{State: "exited", ExitCode: 137, OOMKilled: true, Restarts: 2}); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("finding = %+v, %v", got, err)
	}
}

func TestAContainerThatCannotBeReadIsAnError(t *testing.T) {
	for name, r := range map[string]*diagRunner{
		"gone":   {fail: map[string]error{idWeb: errors.New("no such container")}},
		"broken": {state: map[string]string{idWeb: "not json"}},
	} {
		if _, err := diagnoseOne(t, r, idWeb); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	r := &diagRunner{}
	if _, err := diagnoseOne(t, r, "--all"); err == nil || len(r.calls) != 0 {
		t.Fatalf("an unusable id: %v, %d calls", err, len(r.calls))
	}
}
