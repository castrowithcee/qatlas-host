package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

var _ engine.ContainerKeeper = (*Deployer)(nil)

// StartGroup is a set of containers that start together.
type StartGroup struct {
	// IDs are the containers.
	IDs []string
	// Await are those of them that another service needs healthy.
	Await []string
}

// RunningContainers returns the running containers of the stack in the order they start: those a service depends on
// come in an earlier group.
func (x *Executor) RunningContainers(ctx context.Context, st stacks.Stack, log Logger) ([]StartGroup, error) {
	return x.startGroups(ctx, st, log, func(c Container) bool { return c.State == "running" || c.State == "restarting" })
}

// startGroups returns the containers of the stack that start says, in the order they start.
func (x *Executor) startGroups(ctx context.Context, st stacks.Stack, log Logger, start func(Container) bool) ([]StartGroup, error) {
	cs, err := x.Ps(ctx, st, log)
	if err != nil {
		return nil, err
	}
	cs = slices.DeleteFunc(cs, func(c Container) bool { return !start(c) })
	switch len(cs) {
	case 0:
		return nil, nil
	case 1:
		return []StartGroup{{IDs: []string{cs[0].ID}}}, nil
	}
	depth, awaited, err := x.dependencies(ctx, st, log)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(cs, func(a, b Container) int { return depth[a.Service] - depth[b.Service] })
	var groups []StartGroup
	for i, c := range cs {
		if i == 0 || depth[c.Service] != depth[cs[i-1].Service] {
			groups = append(groups, StartGroup{})
		}
		g := &groups[len(groups)-1]
		g.IDs = append(g.IDs, c.ID)
		if awaited[c.Service] {
			g.Await = append(g.Await, c.ID)
		}
	}
	return groups, nil
}

// dependencies maps each service to the length of the longest depends_on chain below it, and names the services
// another one needs healthy.
func (x *Executor) dependencies(ctx context.Context, st stacks.Stack, log Logger) (depth map[string]int, awaited map[string]bool, err error) {
	raw, err := x.renderConfig(ctx, st, log)
	if err != nil {
		return nil, nil, err
	}
	var cfg struct {
		Services map[string]struct {
			DependsOn map[string]struct {
				Condition string `json:"condition"`
			} `json:"depends_on"`
		} `json:"services"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, nil, errors.New("docker compose config: unexpected output")
	}
	depth, awaited = make(map[string]int, len(cfg.Services)), map[string]bool{}
	var of func(name string) int
	of = func(name string) int {
		if d, ok := depth[name]; ok {
			return d
		}
		depth[name] = 0 // ends a cycle
		d := 0
		for dep, on := range cfg.Services[name].DependsOn {
			d = max(d, of(dep)+1)
			if on.Condition == "service_healthy" {
				awaited[dep] = true
			}
		}
		depth[name] = d
		return d
	}
	for name := range cfg.Services {
		of(name)
	}
	return depth, awaited, nil
}

// StartContainers starts exactly these containers and creates none. Compose would also start what their services
// depend on, so the engine is asked directly.
func (x *Executor) StartContainers(ctx context.Context, st stacks.Stack, log Logger, groups []StartGroup) error {
	var errs []error
	for i, g := range groups {
		c := Command{Name: dockerProgram, Args: append([]string{"start"}, g.IDs...), Dir: st.Dir, Env: x.Env}
		if _, err := x.Do(ctx, log, c, orDefault(x.StartTimeout, DefaultStartTimeout), "docker start"); err != nil {
			errs = append(errs, err)
			continue
		}
		if i < len(groups)-1 && len(g.Await) > 0 {
			x.awaitHealthy(ctx, st, log, g.Await)
		}
	}
	return errors.Join(errs...)
}

// awaitHealthy waits until the health checks of the containers have an answer. The rest starts in any case: a stack
// that ran is better off with a dependency that is late than without its other containers.
func (x *Executor) awaitHealthy(ctx context.Context, st stacks.Stack, log Logger, ids []string) {
	ctx, cancel := context.WithTimeout(ctx, orDefault(x.StartTimeout, DefaultStartTimeout))
	defer cancel()
	for {
		cs, err := x.Ps(ctx, st, log)
		if err == nil && !slices.ContainsFunc(cs, func(c Container) bool { return slices.Contains(ids, c.ID) && c.Health == "starting" }) {
			return
		}
		select {
		case <-ctx.Done():
			log.Printf("a container others depend on is not healthy in time, the others start now")
			return
		case <-time.After(orDefault(x.healthPoll, DefaultPollInterval)):
		}
	}
}

// StartExcept implements engine.ContainerKeeper.
func (d *Deployer) StartExcept(ctx context.Context, st stacks.Stack, off []string, log *engine.Log) error {
	groups, err := d.Exec.startGroups(ctx, st, log, func(c Container) bool {
		// A container of `docker compose run` did its work once.
		return !slices.Contains(off, c.ID) && !strings.Contains(c.Labels, "com.docker.compose.oneoff=True")
	})
	if err != nil {
		return err
	}
	return d.Exec.StartContainers(ctx, st, log, groups)
}

// CheckExcept implements engine.ContainerKeeper. The HTTP check is left out: it may need what is off.
func (d *Deployer) CheckExcept(ctx context.Context, st stacks.Stack, off []string, log *engine.Log) error {
	if st.Rules != nil && !st.Rules.Check.Containers {
		return nil
	}
	if err := d.Checker.checkContainers(ctx, st, log, off...); err != nil {
		return fmt.Errorf("check failed: %w", err)
	}
	return nil
}
