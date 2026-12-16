package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// statsService serves container.stats from the metrics of the runtime database.
type statsService struct {
	// store is nil when the runtime database could not be opened.
	store      *containermetrics.Store
	stackKnown func(string) bool
	now        func() time.Time
}

// registerContainerStatsCommand registers container.stats, a read in the scope of the stack.
func registerContainerStatsCommand(r *control.Registry, s *statsService) error {
	return r.Register(control.ContainerStatsCommand, inStack(reading(s.handle), stackField))
}

func (s *statsService) handle(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ContainerStatsArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if !backup.ValidStack(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	if a.Seconds < control.ContainerStatsMinSeconds || a.Seconds > control.ContainerStatsMaxSeconds {
		return nil, control.NewError(control.CodeInvalid, "the period must be from 1 hour to 1825 days")
	}
	if s.store == nil {
		return nil, control.NewError(control.CodeNoMetrics, "the runtime database of this deploy service cannot be used, so it keeps no history of the containers")
	}
	if !s.stackKnown(a.Stack) {
		return nil, control.NewError(control.CodeNoSuchStack, "no such stack")
	}
	to := s.now().UTC()
	from := to.Add(-time.Duration(a.Seconds) * time.Second)
	list, total, err := s.store.ReadStack(ctx, a.Stack, from, to)
	if err != nil {
		return nil, err
	}
	res := control.ContainerStatsResult{Stack: printable(a.Stack), From: from, To: to, Containers: make([]control.ContainerStats, 0, len(list))}
	for _, m := range list {
		res.Containers = append(res.Containers, containerStats(m))
	}
	if len(list) > 0 {
		oldest := total.Oldest
		res.Oldest, res.UpperBound = &oldest, total.Hourly
		res.Total = &control.ContainerTotal{Memory: totalStats(total.Memory), CPU: totalStats(total.CPU), Pids: totalStats(total.Pids)}
	}
	return res, nil
}

func totalStats(p containermetrics.Peak) control.ResourceStats {
	return control.ResourceStats{Peak: p.Max, P95: p.P95}
}

// resourceStats adds the limit and the utilization; a limit of 0 means none. scale converts the limit to the unit
// of the stat.
func resourceStats(st containermetrics.Stat, limit, scale float64) control.ResourceStats {
	r := control.ResourceStats{Peak: st.Max, P95: st.P95}
	if limit > 0 {
		l, u := limit*scale, st.Max/(limit*scale)*100
		r.Limit, r.Utilization = &l, &u
	}
	return r
}

func containerStats(m containermetrics.Summary) control.ContainerStats {
	c := m.Counters
	out := control.ContainerStats{
		Service: printable(m.Service), Name: printable(m.Container), Samples: m.Samples,
		Memory: resourceStats(m.Memory, float64(m.MemoryLimit), 1),
		// The limit is in thousandths of a core, the CPU in percent of one.
		CPU:  resourceStats(m.CPU, float64(m.CPULimitMilli), 0.1),
		Pids: resourceStats(m.Pids, float64(m.PidsLimit), 1),
		OOM:  c.OOM, OOMKills: c.OOMKill, PidsRefused: c.PidsHits,
	}
	if c.Periods > 0 {
		p := float64(c.Throttled) / float64(c.Periods) * 100
		out.ThrottledPercent = &p
	}
	return out
}
