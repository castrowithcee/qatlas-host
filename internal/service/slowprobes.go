package service

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// checkOptions are what a stack check assumes about the host: the backup switch and the running containers
// whose healthcheck probes late, the limits of the running containers, the stacks the maintenance window skipped, and the join of each stack to its proxy network.
func (r *repoService) checkOptions(ctx context.Context, list []stacks.Stack) []stackcheck.Option {
	return []stackcheck.Option{r.backupOff(), stackcheck.Rootless(r.rootless), stackcheck.SlowProbes(r.slowProbes(ctx)), stackcheck.Limits(r.limitHints(ctx)), stackcheck.WindowSkips(r.windowSkips()), stackcheck.Patches(r.patchHints()), stackcheck.JoinNetworks(r.joinFacts(ctx, list))}
}

// slowProbes lists, by Compose project, the running containers whose first healthcheck probe is due later
// than a run waits by default. Without a reachable engine it finds none.
func (r *repoService) slowProbes(ctx context.Context) map[string][]stackcheck.SlowProbe {
	if r.docker == nil {
		return nil
	}
	list, err := r.docker.List(ctx)
	if err != nil {
		return nil
	}
	out := map[string][]stackcheck.SlowProbe{}
	for _, c := range list {
		project := c.Labels[projectLabel]
		if c.State != "running" || project == "" {
			continue
		}
		d, err := r.docker.Inspect(ctx, c.ID)
		if err != nil || d.HealthCheck == nil {
			continue
		}
		if delay := compose.FirstProbeDelay(d.HealthCheck); delay > compose.DefaultContainerDeadline {
			name := d.Labels[serviceLabel]
			if name == "" {
				name = d.Name
			}
			out[project] = append(out[project], stackcheck.SlowProbe{Container: printable(name), Delay: delay})
		}
	}
	return out
}
