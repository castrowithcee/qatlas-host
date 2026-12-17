package service

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// networkProber asks the engine whether the proxy network of a stack exists; *compose.Deployer implements it.
type networkProber interface {
	ProxyNetworkExists(ctx context.Context, st stacks.Stack, log compose.Logger) (bool, error)
}

// joinFacts collects, by stack name, how the join of each stack in list to its proxy network stands. A stack
// without a working join causes no engine call; without a reachable engine a joined stack reports only its problem.
func (r *repoService) joinFacts(ctx context.Context, list []stacks.Stack) map[string]stackcheck.NetworkJoin {
	if r.joins == nil {
		return nil
	}
	out := map[string]stackcheck.NetworkJoin{}
	var running []dockerContainer // read once, for the first stack whose join has no problem
	listed := false
	for _, st := range list {
		status, err := r.joins.Status(st)
		if st.Err != nil || err != nil || status.State == appnet.StateNone {
			continue
		}
		j := stackcheck.NetworkJoin{Network: printable(status.Network), Problem: printable(status.Problem)}
		if status.State == appnet.StateFile {
			j.File = printable(r.joins.Path(st))
		}
		if len(status.Working()) > 0 {
			if !listed {
				listed, running = true, r.runningContainers(ctx)
			}
			r.joinOnEngine(ctx, st, status, running, &j)
		}
		if j.Problem != "" || j.NetworkMissing || len(j.NotConnected) > 0 {
			out[st.Name] = j
		}
	}
	return out
}

// joinOnEngine sets what the running containers say: a network that is gone, or containers of the joined
// services that are not in it. Nothing running means nothing is out of the network.
func (r *repoService) joinOnEngine(ctx context.Context, st stacks.Stack, status appnet.Status, running []dockerContainer, j *stackcheck.NetworkJoin) {
	var mine []dockerContainer
	for _, c := range running {
		if c.project == st.Name && slices.Contains(status.Working(), c.service) {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 {
		return
	}
	if r.netProbe != nil {
		if ok, err := r.netProbe.ProxyNetworkExists(ctx, st, &projectLog{}); err == nil && !ok {
			j.NetworkMissing = true
			return
		}
	}
	for _, c := range mine {
		if !slices.Contains(c.networks, status.Network) {
			j.NotConnected = append(j.NotConnected, printable(c.name))
		}
	}
}

// dockerContainer is a running container of a Compose project with the networks it is attached to.
type dockerContainer struct {
	project, service, name string
	networks               []string
}

// runningContainers lists the running Compose containers with their networks; without an engine it finds none.
func (r *repoService) runningContainers(ctx context.Context) []dockerContainer {
	if r.docker == nil {
		return nil
	}
	list, err := r.docker.List(ctx)
	if err != nil {
		return nil
	}
	var out []dockerContainer
	for _, c := range list {
		if c.State != "running" || c.Labels[projectLabel] == "" {
			continue
		}
		d, err := r.docker.Inspect(ctx, c.ID)
		if err != nil {
			continue
		}
		dc := dockerContainer{project: c.Labels[projectLabel], service: c.Labels[serviceLabel], name: c.Name}
		for _, n := range d.Networks {
			dc.networks = append(dc.networks, n.Name)
		}
		out = append(out, dc)
	}
	return out
}
