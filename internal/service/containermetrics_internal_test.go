package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// metricsDocker lists the containers; with hang set it answers only when its context ends, as a stuck engine.
type metricsDocker struct {
	Docker
	list []docker.Container
	hang bool
}

func (d *metricsDocker) List(ctx context.Context) ([]docker.Container, error) {
	if d.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return d.list, nil
}

type metricsRig struct {
	t      *testing.T
	root   string
	dock   *metricsDocker
	s      *metricsSampler
	rt     *runtimedb.Store
	logs   *bytes.Buffer
	clock  *monClock
	lookup atomic.Int32
	pid    map[string]int
}

func hexID(n int) string { return strings.Repeat(strconv.Itoa(n), 64)[:64] }

func newMetricsRig(t *testing.T) *metricsRig {
	t.Helper()
	r := &metricsRig{t: t, root: t.TempDir(), dock: &metricsDocker{}, logs: &bytes.Buffer{}, pid: map[string]int{},
		clock: &monClock{now: time.Date(2030, 3, 4, 10, 0, 0, 0, time.UTC)}}
	rt, err := runtimedb.Open(filepath.Join(t.TempDir(), runtimedb.File))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	r.rt = rt
	r.s = &metricsSampler{Docker: r.dock, Store: containermetrics.New(rt), DB: rt, Settings: containermetrics.NewSettings(t.TempDir()),
		Clock: r.clock, Interval: time.Minute, Reader: cgroup.Reader{Root: r.root}, Log: slog.New(slog.NewTextHandler(r.logs, nil)),
		StackDirs: func() map[string]string { return map[string]string{"web": "/srv/stacks/web"} },
		PID: func(_ context.Context, id string) (int, error) {
			r.lookup.Add(1)
			if p, ok := r.pid[id]; ok {
				return p, nil
			}
			return 0, errors.New("no such container")
		}}
	r.s.pids = map[string]int{}
	r.put("sys/fs/cgroup/cgroup.controllers", "cpu memory pids\n")
	return r
}

func (r *metricsRig) put(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// container makes a running container with a cgroup whose process is pid.
func (r *metricsRig) container(id string, pid int, project, dir string, cpu, mem int) docker.Container {
	r.pid[id] = pid
	d := "sys/fs/cgroup/docker/" + id + "/"
	r.put("proc/"+strconv.Itoa(pid)+"/cgroup", "0::/docker/"+id+"\n")
	r.put(d+"memory.current", strconv.Itoa(mem)+"\n")
	r.put(d+"pids.current", "3\n")
	r.put(d+"cpu.stat", "usage_usec "+strconv.Itoa(cpu)+"\n")
	return docker.Container{ID: id, Name: project + "-app-1", State: "running", Labels: map[string]string{
		"com.docker.compose.project": project, "com.docker.compose.project.working_dir": dir, serviceLabel: "app"}}
}

func (r *metricsRig) read() map[string]containermetrics.Summary {
	r.t.Helper()
	got, err := r.s.Store.Read(context.Background(), "", r.clock.now.Add(-time.Hour), r.clock.now.Add(time.Hour))
	if err != nil {
		r.t.Fatal(err)
	}
	out := map[string]containermetrics.Summary{}
	for _, s := range got {
		out[s.Stack] = s
	}
	return out
}

func (r *metricsRig) step() {
	r.t.Helper()
	r.clock.now = r.clock.now.Add(time.Minute)
	r.s.step(context.Background())
}

func TestSamplerStoresOnlyRunningContainersOfOwnStacks(t *testing.T) {
	r := newMetricsRig(t)
	own := r.container(hexID(1), 101, "web", "/srv/stacks/web", 0, 5000)
	stopped := r.container(hexID(2), 102, "web", "/srv/stacks/web", 0, 1)
	stopped.State, stopped.Name = "exited", "web-job-1"
	foreign := r.container(hexID(3), 103, "other", "/srv/other", 0, 1)
	moved := r.container(hexID(4), 104, "web", "/elsewhere", 0, 1) // same project name, other folder
	r.dock.list = []docker.Container{own, stopped, foreign, moved}
	r.step()
	got := r.read()
	if len(got) != 1 || got["web"].Container != "web-app-1" || got["web"].Service != "app" || got["web"].Memory.Max != 5000 {
		t.Fatalf("stored = %+v", got)
	}
}

func TestSamplerAsksTheEngineOncePerContainerAndAgainOnceWhenTheReadingFails(t *testing.T) {
	r := newMetricsRig(t)
	id := hexID(1)
	r.dock.list = []docker.Container{r.container(id, 101, "web", "/srv/stacks/web", 0, 10)}
	for i := 0; i < 3; i++ {
		r.step()
	}
	if r.lookup.Load() != 1 {
		t.Fatalf("lookups = %d, want 1", r.lookup.Load())
	}
	// The container restarted: its process is another one, the remembered one reads nothing any more.
	if err := os.Remove(filepath.Join(r.root, "proc/101/cgroup")); err != nil {
		t.Fatal(err)
	}
	r.dock.list = []docker.Container{r.container(id, 202, "web", "/srv/stacks/web", 0, 20)}
	r.step()
	if r.lookup.Load() != 2 || r.read()["web"].Samples != 4 {
		t.Fatalf("lookups = %d, stored = %+v", r.lookup.Load(), r.read())
	}
}

func TestSamplerOnCgroupV1RecordsNothingAndSaysSoOnce(t *testing.T) {
	r := newMetricsRig(t)
	r.dock.list = []docker.Container{r.container(hexID(1), 101, "web", "/srv/stacks/web", 0, 10)}
	if err := os.Remove(filepath.Join(r.root, "sys/fs/cgroup/cgroup.controllers")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		r.step()
	}
	if len(r.read()) != 0 || strings.Count(r.logs.String(), "level=WARN") != 1 || r.lookup.Load() != 0 {
		t.Fatalf("stored = %+v, log = %q, lookups = %d", r.read(), r.logs.String(), r.lookup.Load())
	}
}

func TestSamplerSaysOnceWhenNoCgroupCanBeRead(t *testing.T) {
	r := newMetricsRig(t)
	c := r.container(hexID(1), 101, "web", "/srv/stacks/web", 0, 10)
	if err := os.RemoveAll(filepath.Join(r.root, "sys/fs/cgroup/docker")); err != nil {
		t.Fatal(err)
	}
	r.dock.list = []docker.Container{c}
	for i := 0; i < 4; i++ {
		r.step()
	}
	if len(r.read()) != 0 || strings.Count(r.logs.String(), "level=WARN") != 1 {
		t.Fatalf("stored = %+v, log = %q", r.read(), r.logs.String())
	}
}

func TestSamplerDoesNotWaitForAStuckEngine(t *testing.T) {
	r := newMetricsRig(t)
	r.dock.hang = true
	r.s.Interval = 50 * time.Millisecond
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.s.step(context.Background())
	}()
	testwait.Until(t, 10*time.Second, "the reading ends although the engine does not answer", func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

func TestSamplerWithoutADatabaseDoesNothing(t *testing.T) {
	r := newMetricsRig(t)
	r.s.Store = nil
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.s.run(context.Background())
	}()
	testwait.Until(t, 10*time.Second, "run returns without a store", func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
	if r.lookup.Load() != 0 {
		t.Fatal("the engine was asked")
	}
}

// Every hour the sampler closes the hours, takes the retention from the settings file and prunes.
func TestSamplerMaintainsHoursAndRetentionEveryHour(t *testing.T) {
	r := newMetricsRig(t)
	r.dock.list = []docker.Container{r.container(hexID(1), 101, "web", "/srv/stacks/web", 0, 10)}
	r.step()
	if _, err := r.s.Settings.Update(30 * 24 * time.Hour); err != nil {
		t.Fatal(err)
	}
	if r.rt.Retention() != containermetrics.DefaultKeep {
		t.Fatalf("retention = %v", r.rt.Retention())
	}
	r.clock.now = r.clock.now.Add(2 * time.Hour)
	r.s.step(context.Background())
	if r.rt.Retention() != 30*24*time.Hour {
		t.Fatalf("retention = %v", r.rt.Retention())
	}
	var hours int
	if err := r.rt.DB().QueryRow("SELECT count(*) FROM container_metrics_hour").Scan(&hours); err != nil || hours != 1 {
		t.Fatalf("hours = %d, %v", hours, err)
	}
}

// A settings file that cannot be used is named once an hour, and no hour is deleted early.
func TestSamplerDeletesNoHourEarlyWhenTheSettingsFileIsBroken(t *testing.T) {
	r := newMetricsRig(t)
	if _, err := r.s.Settings.Update(400 * 24 * time.Hour); err != nil {
		t.Fatal(err)
	}
	r.s.step(context.Background())
	if err := os.WriteFile(r.s.Settings.Path(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.clock.now = r.clock.now.Add(2 * time.Hour)
	r.s.step(context.Background())
	if r.rt.Retention() != containermetrics.MaxKeep || !strings.Contains(r.logs.String(), r.s.Settings.Path()) {
		t.Fatalf("retention = %v, log = %q", r.rt.Retention(), r.logs.String())
	}
}
