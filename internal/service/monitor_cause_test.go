package service

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

// diagnosing makes the rig answer every diagnosis with f and records the container ids asked for.
func (r *monRig) diagnosing(f engine.ContainerFinding, err error) *[]string {
	var asked []string
	r.mon.Diagnose = func(_ context.Context, _ string, c docker.Container) (engine.ContainerFinding, error) {
		asked = append(asked, c.ID)
		return f, err
	}
	return &asked
}

func TestMonitorNamesTheCauseOfAnUnhealthyContainerInEventStateAndLog(t *testing.T) {
	r := newMonRig(t)
	found := engine.ContainerFinding{Service: "app", State: "running", Health: "unhealthy",
		Probes: []engine.HealthProbe{{ExitCode: -1, Output: "cannot fork"}}, Lines: []string{"worker started"}}
	asked := r.diagnosing(found, nil)
	app := ctr("c1", "app")
	app.Health = "unhealthy"
	r.dock.list = []docker.Container{app, ctr("c2", "db")}
	r.poll(30 * time.Second)
	r.poll(r.mon.UnhealthyAfter + time.Second)
	r.poll(30 * time.Second)

	r.wantEvents(1, 0)
	if !reflect.DeepEqual(*asked, []string{"c1"}) {
		t.Fatalf("diagnosed = %v, want the failed container once", *asked)
	}
	if ev := r.events[0]; ev.Finding == nil || !reflect.DeepEqual(*ev.Finding, found) || ev.Cause != "" {
		t.Fatalf("event = %+v", ev)
	}
	if f := r.eng.states["web"].Failure; f == nil || f.Finding == nil || f.Finding.Probes[0].Output != "cannot fork" {
		t.Fatalf("stored failure = %+v", f)
	}
}

func TestMonitorNamesExitCodeMemoryAndRestartsOfAnExit(t *testing.T) {
	r := newMonRig(t)
	r.diagnosing(engine.ContainerFinding{Service: "app", State: "exited", ExitCode: 137, OOMKilled: true, Restarts: 2}, nil)
	app := ctr("c1", "app")
	app.State, app.Status = "exited", "Exited (137) 1 second ago"
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	if ev := r.events[0]; ev.Cause != notifier.CauseOOM || ev.Finding == nil || ev.Finding.ExitCode != 137 {
		t.Fatalf("event = %+v", ev)
	}
	if f := r.eng.states["web"].Failure; f.Cause != notifier.CauseOOM {
		t.Fatalf("stored failure = %+v", f)
	}
}

func TestMonitorTakesTheExitCodeOfARestartLoopFromTheEvents(t *testing.T) {
	r := newMonRig(t)
	r.diagnosing(engine.ContainerFinding{Service: "app", State: "running", Restarts: 3}, nil)
	app := ctr("c1", "app")
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	r.mon.events.take(docker.Event{Action: "die", ActorID: "c1", Time: r.clock.now,
		Attributes: map[string]string{projectLabel: "web", "exitCode": "78"}}, r.clock.now)
	app.RestartCount = restartRise
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	if ev := r.events[0]; ev.Kind != engine.FailureRestartLoop || ev.Finding == nil || ev.Finding.ExitCode != 78 {
		t.Fatalf("event = %+v, finding %+v", ev, ev.Finding)
	}
}

func TestMonitorReportsAFailureItCannotDiagnose(t *testing.T) {
	r := newMonRig(t)
	r.diagnosing(engine.ContainerFinding{}, errors.New("engine unreachable"))
	app := ctr("c1", "app")
	app.State, app.Status = "exited", "Exited (1) 1 second ago"
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	if r.events[0].Finding != nil || !strings.Contains(r.logs.String(), "cause of a container failure cannot be read") {
		t.Fatalf("event = %+v, log %s", r.events[0], r.logs)
	}
}

func TestMonitorDiagnosesBeforeARestartTakesTheStateAway(t *testing.T) {
	r := newMonRig(t)
	var order []string
	r.mon.Diagnose = func(context.Context, string, docker.Container) (engine.ContainerFinding, error) {
		order = append(order, "diagnose")
		return engine.ContainerFinding{State: "exited", ExitCode: 1}, nil
	}
	r.mon.RepairDelays[0] = 0
	r.eng.onRestart = func() { order = append(order, "restart") }
	app := ctr("c1", "app")
	app.State, app.Status = "exited", "Exited (1) 1 second ago"
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	if !reflect.DeepEqual(order, []string{"diagnose", "restart"}) {
		t.Fatalf("order = %v", order)
	}
}

func TestAFindingIsRedactedBeforeItIsCutAndHoldsNoControlCharacters(t *testing.T) {
	secret := "invented-" + rand.Text()
	pad := strings.Repeat("x", engine.MaxFindingText-len(secret)/2)
	redact := func(s string) string { return strings.ReplaceAll(s, secret, "[redacted]") }
	f := cleanFinding(engine.ContainerFinding{Service: "app", State: "running",
		Probes: []engine.HealthProbe{{ExitCode: 1, Output: "refused\nby " + secret + "\n"}},
		Lines:  []string{"start", pad + secret, "a\x1b[31m\tb\r", ""}}, redact)
	if got := f.Probes[0].Output; got != "refused by [redacted]" {
		t.Errorf("output = %q", got)
	}
	if len(f.Lines) != 3 || strings.Contains(strings.Join(f.Lines, ""), secret[:12]) || f.Lines[2] != "a�[31m b" ||
		len([]rune(f.Lines[1])) > engine.MaxFindingText {
		t.Errorf("lines = %q", f.Lines)
	}
}

func TestTheStatusNamesTheCauseOfAnOpenFailure(t *testing.T) {
	since := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	for want, f := range map[string]engine.Failure{
		"since 2026-05-04T03:00:00Z: unhealthy web-app-1; healthcheck exit code 1: refused": {Kind: engine.FailureUnhealthy,
			Finding: &engine.ContainerFinding{State: "running", Probes: []engine.HealthProbe{{ExitCode: 1, Output: "refused"}}}},
		"since 2026-05-04T03:00:00Z: exited web-app-1; killed for lack of memory; exit code 137, 2 restarts": {Kind: engine.FailureExited,
			Cause: notifier.CauseOOM, Finding: &engine.ContainerFinding{State: "exited", ExitCode: 137, Restarts: 2}},
		"since 2026-05-04T03:00:00Z: missing web-app-1": {Kind: engine.FailureMissing},
	} {
		f.Container, f.Since = "web-app-1", since
		if got := failureDetail(f); got != want {
			t.Errorf("detail = %q, want %q", got, want)
		}
	}
}

func TestMonitorNamesTheResourceAtItsLimitAsTheCause(t *testing.T) {
	r := newMonRig(t)
	r.diagnosing(engine.ContainerFinding{Service: "app", State: "exited", ExitCode: 1, Resources: &resourcecheck.Check{
		Bottlenecks: []resourcecheck.Bottleneck{{Kind: resourcecheck.Pids, Used: 256, Limit: 256, Hits: 3}}}}, nil)
	app := ctr("c1", "app")
	app.State, app.Status = "exited", "Exited (1) 1 second ago"
	r.dock.list = []docker.Container{app}
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	f := r.eng.states["web"].Failure
	if r.events[0].Cause != resourcecheck.Pids || f.Cause != resourcecheck.Pids || !strings.Contains(failureDetail(*f), "; its process limit is reached; exit code 1") {
		t.Fatalf("event = %+v, failure %+v", r.events[0], f)
	}
}
