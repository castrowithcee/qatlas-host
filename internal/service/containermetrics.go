package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/cgroup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/failurehistory"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

const (
	defaultMetricsInterval = time.Minute
	// metricsMaintenance is the time between two closings of hours and prunings.
	metricsMaintenance = time.Hour
	metricsWriteWait   = 30 * time.Second
)

// pidSource returns the main process of a running container; the engine client implements it.
type pidSource interface {
	Pid(ctx context.Context, id string) (int, error)
}

// metricsParts are what the container metrics of an instance consist of; db and store are nil when the runtime
// database cannot be used, file when the instance has no state directory.
type metricsParts struct {
	file  *containermetrics.Settings
	db    *runtimedb.Store
	store *containermetrics.Store
	// limits assesses the limits of the containers; nil without a state directory.
	limits *limitsService
	// history is nil when the runtime database cannot be used.
	history *failurehistory.Store
}

// sampler returns the sampler of the parts; it does nothing without a store or a way to find the process of a
// container.
func (p *metricsParts) sampler(dock Docker, clock engine.Clock, stackDirs func() map[string]string, warn func(containermetrics.Notice), log *slog.Logger) *metricsSampler {
	m := &metricsSampler{Docker: dock, Store: p.store, DB: p.db, Settings: p.file, Clock: clock, StackDirs: stackDirs, Limits: p.limits, Warn: warn, Log: log}
	if ps, ok := dock.(pidSource); ok {
		m.PID = ps.Pid
	}
	return m
}

// metricsSampler reads the cgroup of every running container of the own stacks of this instance every interval
// and stores what it shows. It also closes the hours and applies the retention every hour. A container whose
// readings fail is skipped, and a lasting problem is logged once.
type metricsSampler struct {
	Docker    Docker
	PID       func(ctx context.Context, id string) (int, error)
	Store     *containermetrics.Store
	DB        *runtimedb.Store
	Settings  *containermetrics.Settings
	Clock     engine.Clock // gives the time of a reading; nil means the system clock
	Interval  time.Duration
	StackDirs func() map[string]string
	Reader    cgroup.Reader
	// Limits and Warn warn about a container near a limit, see warnLimits; without them nothing is assessed.
	Limits *limitsService
	Warn   func(containermetrics.Notice)
	Log    *slog.Logger

	// pids holds the main process of each container ID read, so the engine is asked once per container.
	pids       map[string]int
	maintained time.Time
	// assessed is the time of the last assessment of the limits.
	assessed time.Time
	// problem is the kind of the condition that was logged last, so it is logged once until it ends.
	problem string
}

func (m *metricsSampler) run(ctx context.Context) {
	if m.Store == nil || m.PID == nil {
		return
	}
	if m.Clock == nil {
		m.Clock = realMonitorClock{}
	}
	if m.Interval <= 0 {
		m.Interval = defaultMetricsInterval
	}
	m.pids = map[string]int{}
	for {
		m.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(m.Interval): // real time: a timer on a test clock would be mistaken for one the window tests wait for
		}
	}
}

// note logs a condition once; an empty kind says that all is well again.
func (m *metricsSampler) note(kind, msg string, err error) {
	if kind != "" && kind != m.problem {
		m.Log.Warn(msg, "error", err)
	}
	m.problem = kind
}

func (m *metricsSampler) step(ctx context.Context) {
	now := m.Clock.Now()
	ctx, cancel := context.WithTimeout(ctx, m.Interval)
	defer cancel()
	if d := now.Sub(m.maintained); m.maintained.IsZero() || d >= metricsMaintenance || d < 0 {
		m.maintained = now
		m.maintain(ctx, now)
	}
	if err := m.Reader.Supported(); err != nil {
		m.note("cgroup", "container metrics are not recorded: the cgroups of the containers cannot be read", err)
		return
	}
	dirs := m.StackDirs()
	if len(dirs) == 0 {
		return
	}
	lctx, lcancel := context.WithTimeout(ctx, monitorListTimeout)
	all, err := m.Docker.List(lctx)
	lcancel()
	if err != nil {
		m.note("list", "container metrics are not recorded: the containers cannot be listed", err)
		return
	}
	projects, _ := docker.Group(all)
	var samples []containermetrics.Sample
	var readErr error
	seen := map[string]int{}
	for _, p := range projects {
		if kind, _ := classify(p.Name, p.WorkingDir, dirs); kind != control.ContainerKindOwn {
			continue
		}
		for _, c := range p.Containers {
			if c.State != "running" {
				continue
			}
			st, pid, err := m.read(ctx, c.ID)
			if err != nil {
				readErr = err
				continue
			}
			seen[c.ID] = pid
			samples = append(samples, containermetrics.Sample{Stack: p.Name, Container: c.Name, Service: c.Labels[serviceLabel], ID: c.ID, Stats: st})
		}
	}
	m.pids = seen
	if len(samples) == 0 && readErr != nil {
		m.note("read", "container metrics are not recorded: the cgroups of the containers cannot be read", readErr)
		return
	}
	m.record(ctx, now, samples)
}

// record stores the readings and reports the containers near a limit.
func (m *metricsSampler) record(ctx context.Context, now time.Time, samples []containermetrics.Sample) {
	wctx, wcancel := context.WithTimeout(ctx, metricsWriteWait)
	defer wcancel()
	refused, err := m.Store.Write(wctx, now, samples)
	if err != nil {
		m.note("write", "container metrics cannot be stored", err)
		return
	}
	if err := m.warnLimits(ctx, now, refused); err != nil {
		m.note("limits", "containers near a limit are not reported: the assessment of the limits failed", err)
		return
	}
	m.note("", "", nil)
}

// read returns the cgroup values of a container with its main process. A process that was remembered and no
// longer fits is looked up once more, because the container may have restarted.
func (m *metricsSampler) read(ctx context.Context, id string) (cgroup.Stats, int, error) {
	pid, cached := m.pids[id]
	for {
		if !cached {
			pctx, cancel := context.WithTimeout(ctx, monitorListTimeout)
			p, err := m.PID(pctx, id)
			cancel()
			if err != nil {
				return cgroup.Stats{}, 0, err
			}
			pid = p
		}
		st, err := m.Reader.Read(pid, id)
		if err == nil || !cached {
			return st, pid, err
		}
		cached = false
	}
}

// maintain closes the hours, takes over the retention of the hours from the settings file and prunes. While
// the file cannot be used the hours are kept for the longest time.
func (m *metricsSampler) maintain(ctx context.Context, now time.Time) {
	if err := m.Settings.Apply(m.DB); err != nil {
		m.Log.Warn("the settings file of the container metrics cannot be used; the hourly values are kept for the longest time",
			"file", m.Settings.Path(), "error", printable(err.Error()))
	}
	if err := m.Store.Compact(ctx, now); err != nil {
		m.Log.Warn("the hours of the container metrics cannot be closed", "error", err)
	}
	if err := m.DB.Prune(ctx, now); err != nil {
		m.Log.Warn("the retention of the container metrics was not applied", "error", err)
	}
}
