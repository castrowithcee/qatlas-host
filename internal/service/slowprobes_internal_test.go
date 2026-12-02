package service

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
)

type probeDocker struct {
	Docker
	list    []docker.Container
	details map[string]docker.Details
}

func (p probeDocker) List(context.Context) ([]docker.Container, error) { return p.list, nil }
func (p probeDocker) Inspect(_ context.Context, ref string) (docker.Details, error) {
	return p.details[ref], nil
}

func TestSlowProbesListsOnlyRunningContainersWithALateFirstProbe(t *testing.T) {
	label := map[string]string{projectLabel: "demo-stack", serviceLabel: "app"}
	run := func(id string, h *docker.HealthCheck) (docker.Container, docker.Details) {
		return docker.Container{ID: id, State: "running", Labels: label},
			docker.Details{Container: docker.Container{ID: id, Name: id, Labels: label}, HealthCheck: h}
	}
	var d probeDocker
	d.details = map[string]docker.Details{}
	for id, h := range map[string]*docker.HealthCheck{
		"slow":         {Interval: 5 * time.Minute},
		"default":      {},
		"short":        {Interval: time.Minute},
		"start-period": {Interval: 5 * time.Minute, StartPeriod: time.Minute, StartInterval: 5 * time.Second},
		"period-only":  {Interval: time.Hour, StartPeriod: 30 * time.Second},
		"none":         nil,
	} {
		c, det := run(id, h)
		d.list, d.details[id] = append(d.list, c), det
	}
	stopped, det := run("stopped", &docker.HealthCheck{Interval: time.Hour})
	stopped.State = "exited"
	d.list, d.details["stopped"] = append(d.list, stopped), det

	got := (&repoService{hostFacts: hostFacts{docker: d}}).slowProbes(context.Background())["demo-stack"]
	if len(got) != 1 || got[0].Container != "app" || got[0].Delay != 5*time.Minute {
		t.Errorf("slow probes = %+v", got)
	}
	if (&repoService{}).slowProbes(context.Background()) != nil {
		t.Error("without an engine client there must be no probes")
	}
}
