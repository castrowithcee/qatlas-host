package service_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	lblDependsOn = "com.docker.compose.depends_on"
	lblService   = "com.docker.compose.service"
)

type oneShotDeployer struct {
	fakeDeployer
	once  compose.OneShots
	err   error
	reads atomic.Int32
}

func (d *oneShotDeployer) OneShots(context.Context, stacks.Stack, compose.Logger) (compose.OneShots, error) {
	d.reads.Add(1)
	return d.once, d.err
}

func exited(id, project, dir, service, status string) docker.Container {
	c := running(id, project+"-"+service+"-1", map[string]string{lblProject: project, lblDir: dir, lblService: service})
	c.State, c.Status, c.StartedAt = "exited", status, time.Time{}
	return c
}

func up(id, project, dir, service string) docker.Container {
	c := running(id, project+"-"+service+"-1", map[string]string{lblProject: project, lblDir: dir, lblService: service})
	c.Health = "healthy"
	return c
}

const (
	done   = "Exited (0) 2 minutes ago"
	failed = "Exited (1) 2 minutes ago"
)

func TestContainerListShowsFinishedOneShots(t *testing.T) {
	fd := &fakeDocker{}
	dep := &oneShotDeployer{once: compose.OneShots{"migrate": false}}
	h := boundWith(t, dep, nil, withDocker(fd))
	own := filepath.Join(h.dir, "demo-stack")
	web := func() docker.Container { return up("w", "demo-stack", own, "web") }
	migrate := func(status string) docker.Container { return exited("m", "demo-stack", own, "migrate", status) }
	stopped := exited("w", "demo-stack", own, "web", done)

	// A foreign project: only a waiting service of the same project tells, and only by an exact entry.
	foreign := func(project, label string) []docker.Container {
		w := up(project+"w", project, "/srv/x", "web")
		w.Labels[lblDependsOn] = label
		return []docker.Container{w, exited(project+"m", project, "/srv/x", "migrate", done)}
	}
	oneOff := foreign("oneoff", "migrate:service_completed_successfully:false")
	oneOff[0].Labels["com.docker.compose.oneoff"] = "True"
	other := up("o", "other", "/srv/o", "web")
	other.Labels[lblDependsOn] = "migrate:service_completed_successfully:false"

	const fin, stop, ok = control.ContainerFinished, control.ContainerStopped, control.ContainerOK
	for name, tc := range map[string]struct {
		list             []docker.Container
		kind, project    string
		group, container string // container is the state of the migrate container
	}{
		"finished one-shot":     {[]docker.Container{web(), migrate(done)}, "own", "demo-stack", ok, fin},
		"failed one-shot":       {[]docker.Container{web(), migrate(failed)}, "own", "demo-stack", stop, stop},
		"no restart, no waiter": {[]docker.Container{web(), exited("m", "demo-stack", own, "job", done)}, "own", "demo-stack", stop, stop},
		"stopped stack":         {[]docker.Container{stopped, migrate(done)}, "own", "demo-stack", stop, fin},
		"only finished":         {[]docker.Container{migrate(done)}, "own", "demo-stack", fin, fin},
		"foreign with waiter": {foreign("f", "db:service_started:true,migrate:service_completed_successfully:false"),
			"foreign", "f", ok, fin},
		"foreign without":     {foreign("f", ""), "foreign", "f", stop, stop},
		"name is no prefix":   {foreign("f", "migrate-db:service_completed_successfully:false"), "foreign", "f", stop, stop},
		"condition is exact":  {foreign("f", "migrate:service_completed_successfullyx:false"), "foreign", "f", stop, stop},
		"waiter is a one-off": {oneOff, "foreign", "oneoff", stop, stop},
		"waiter elsewhere":    {append(foreign("f", ""), other), "foreign", "f", stop, stop},
	} {
		fd.list = tc.list
		var res control.ContainerListResult
		if err := h.call(control.ContainerListCommand, control.ContainerListArgs{}, &res); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		g := groupByName(t, res, tc.kind, tc.project)
		last := g.Containers[len(g.Containers)-1]
		for _, c := range g.Containers {
			if !strings.HasSuffix(c.Name, "-web-1") {
				last = c
			}
		}
		if g.State != tc.group || last.State != tc.container {
			t.Errorf("%s: group = %s, container = %s; want %s and %s", name, g.State, last.State, tc.group, tc.container)
		}
	}
}

func TestContainerFinishedReadsTheConfigurationSparingly(t *testing.T) {
	for name, readErr := range map[string]error{"readable": nil, "unreadable": errors.New("config")} {
		fd := &fakeDocker{}
		dep := &oneShotDeployer{once: compose.OneShots{"migrate": false}, err: readErr}
		h := boundWith(t, dep, nil, withDocker(fd))
		own := filepath.Join(h.dir, "demo-stack")
		m := exited("m", "demo-stack", own, "migrate", done)
		w := up("w", "demo-stack", own, "web")
		list := func(want string, reads int32) {
			t.Helper()
			var res control.ContainerListResult
			if err := h.call(control.ContainerListCommand, control.ContainerListArgs{}, &res); err != nil {
				t.Fatal(err)
			}
			got := groupByName(t, res, control.ContainerKindOwn, "demo-stack").State
			if got != want || dep.reads.Load() != reads {
				t.Fatalf("%s: state = %s, reads = %d; want %s and %d", name, got, dep.reads.Load(), want, reads)
			}
		}
		want := control.ContainerOK
		if readErr != nil {
			want = control.ContainerStopped
		}
		fd.list = []docker.Container{w}
		list(control.ContainerOK, 0)
		fd.list = []docker.Container{m, w}
		list(want, 1)
		list(want, 1)
		// a rollout creates containers anew, an edit changes a compose file
		w.ID = "w2"
		fd.list = []docker.Container{m, w}
		list(want, 2)
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(own, "compose.yaml"), later, later); err != nil {
			t.Fatal(err)
		}
		list(want, 3)
		// the label of a waiting service is enough
		w.Labels[lblDependsOn] = "migrate:service_completed_successfully:false"
		w.ID = "w3"
		fd.list = []docker.Container{m, w}
		list(control.ContainerOK, 3)
	}
}

func TestContainerDetailShowsAFinishedOneShot(t *testing.T) {
	dep := &oneShotDeployer{once: compose.OneShots{"migrate": false}}
	fd := &fakeDocker{}
	h := boundWith(t, dep, nil, withDocker(fd))
	m := exited("m", "demo-stack", filepath.Join(h.dir, "demo-stack"), "migrate", done)
	fd.list = []docker.Container{m}
	m.Status = "" // as Inspect reads it
	fd.details = map[string]docker.Details{m.Name: {Container: m}}
	var res control.ContainerDetail
	if err := h.call(control.ContainerGetCommand, control.ContainerGetArgs{Name: m.Name}, &res); err != nil {
		t.Fatal(err)
	}
	if res.State != control.ContainerFinished {
		t.Fatalf("state = %s", res.State)
	}
}

func TestContainerStartOfAFinishedOneShotSucceeds(t *testing.T) {
	dep := &oneShotDeployer{once: compose.OneShots{"migrate": false}}
	fd := &fakeDocker{}
	// the container ends again before the wait is over
	fd.waitFn = func(context.Context) ([]docker.WaitResult, error) {
		fd.setState("exited")("m")
		return []docker.WaitResult{{Reason: "exited"}}, nil
	}
	h := boundWith(t, dep, nil, withDocker(fd))
	m := exited("m", "demo-stack", filepath.Join(h.dir, "demo-stack"), "migrate", done)
	fd.list = []docker.Container{m}
	m.Status = ""
	fd.details = map[string]docker.Details{m.Name: {Container: m}, m.ID: {Container: m}}
	var res control.ContainerActionResult
	if err := h.call(control.ContainerStartCommand, control.ContainerActionArgs{Name: m.Name}, &res); err != nil {
		t.Fatal(err)
	}
	if res.State != control.ContainerFinished || res.NotReady != "" {
		t.Fatalf("state = %s, not ready = %q", res.State, res.NotReady)
	}
}

// A permanent service with on-failure may end with exit code 0 when somebody stops it.
func TestAStoppedServiceIsNotFinished(t *testing.T) {
	dep := &oneShotDeployer{once: compose.OneShots{"worker": false}}
	fd := &fakeDocker{}
	h := boundWith(t, dep, nil, withDocker(fd))
	own := filepath.Join(h.dir, "demo-stack")
	const id = "0123456789ab"
	w := exited(id, "demo-stack", own, "worker", done)
	fd.list = []docker.Container{w}
	fd.details = map[string]docker.Details{w.Name: {Container: w}, id: {Container: w}}
	state := func() (group, container string) {
		t.Helper()
		var res control.ContainerListResult
		if err := h.call(control.ContainerListCommand, control.ContainerListArgs{}, &res); err != nil {
			t.Fatal(err)
		}
		g := groupByName(t, res, control.ContainerKindOwn, "demo-stack")
		return g.State, g.Containers[0].State
	}
	if g, c := state(); g != control.ContainerFinished || c != control.ContainerFinished {
		t.Fatalf("before: group = %s, container = %s", g, c)
	}
	var res control.ContainerActionResult
	if err := h.call(control.ContainerStopCommand, control.ContainerActionArgs{Name: w.Name}, &res); err != nil || res.State != control.ContainerStopped {
		t.Fatalf("stop: %v, state = %s", err, res.State)
	}
	if g, c := state(); g != control.ContainerStopped || c != control.ContainerStopped {
		t.Fatalf("container stopped: group = %s, container = %s", g, c)
	}
	if err := h.call(control.ContainerStartCommand, control.ContainerActionArgs{Name: w.Name}, nil); err != nil {
		t.Fatal(err)
	}
	fd.list = []docker.Container{w}
	if err := h.call(control.StackStopCommand, control.StackActionArgs{Stack: "demo-stack"}, nil); err != nil {
		t.Fatal(err)
	}
	if g, _ := state(); g != control.ContainerStopped {
		t.Fatalf("stack stopped: group = %s", g)
	}
}
