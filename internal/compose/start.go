package compose

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

var _ engine.ContainerCreator = (*Deployer)(nil)

// MissingContainers implements engine.ContainerCreator.
func (d *Deployer) MissingContainers(ctx context.Context, st stacks.Stack, log *engine.Log) (bool, error) {
	return d.Exec.MissingContainers(ctx, st, log)
}

// Create implements engine.ContainerCreator.
func (d *Deployer) Create(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	return d.Exec.Create(ctx, st, log)
}

// NetworkGone implements engine.ContainerCreator.
func (d *Deployer) NetworkGone(ctx context.Context, st stacks.Stack, log *engine.Log) (bool, error) {
	return d.Exec.NetworkGone(ctx, st, log)
}

// Recreate implements engine.ContainerCreator.
func (d *Deployer) Recreate(ctx context.Context, st stacks.Stack, log *engine.Log) error {
	return d.Exec.Recreate(ctx, st, log)
}

// Create creates the missing containers and networks of the stack and starts all. Existing containers are not
// recreated, also when their configuration differs, and only an image that is not on the host is pulled.
func (x *Executor) Create(ctx context.Context, st stacks.Stack, log Logger) error {
	return x.upWith(ctx, st, log, "--no-recreate", "--pull", "missing")
}

// Recreate creates every container of the stack anew, with its missing networks, and starts all. Volumes stay, and only
// an image that is not on the host is pulled.
func (x *Executor) Recreate(ctx context.Context, st stacks.Stack, log Logger) error {
	return x.upWith(ctx, st, log, "--force-recreate", "--pull", "missing")
}

// NetworkGone reports whether no container of the stack runs and one of them needs a network that is gone.
func (x *Executor) NetworkGone(ctx context.Context, st stacks.Stack, log Logger) (bool, error) {
	cs, err := x.Ps(ctx, st, log)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(cs, func(c Container) bool { return isOwn(c) && isUp(c) }) {
		return false, nil
	}
	return x.lostNetwork(ctx, st, log, cs)
}

// lostNetwork reports whether one of the containers cs that does not run belongs to a service of the compose files and
// needs a network that is gone. A container holds the ID of its network, so a new network of the same name does not
// serve it. Only one that never started has just the name, and the default bridge, which gets a new ID whenever Docker
// starts, serves by its name.
func (x *Executor) lostNetwork(ctx context.Context, st stacks.Stack, log Logger, cs []Container) (bool, error) {
	want, err := x.wantedContainers(ctx, st, log)
	if err != nil {
		return false, err
	}
	var ids []string
	for _, c := range cs {
		if isOwn(c) && !isUp(c) && want[c.Service] > 0 {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	inspect := x.engineCall(append([]string{"container", "inspect", "--format", neededNetworks}, ids...)...)
	needed, err := x.stdoutLines(ctx, log, inspect, "docker container inspect")
	if err != nil || len(needed) == 0 {
		return false, err
	}
	have, err := x.stdoutLines(ctx, log, x.engineCall("network", "ls", "--no-trunc", "--format", "{{.ID}}\n{{.Name}}"), "docker network ls")
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(needed, func(n string) bool { return !slices.Contains(have, n) }), nil
}

const neededNetworks = `{{range $name, $n := .NetworkSettings.Networks}}` +
	`{{if eq $name "bridge" "host" "none"}}{{$name}}{{else}}{{or $n.NetworkID $name}}{{end}}{{println}}{{end}}`

// isOwn tells a container of a service from one of "compose run".
func isOwn(c Container) bool { return !strings.Contains(c.Labels, "com.docker.compose.oneoff=True") }

func isUp(c Container) bool {
	return c.State == "running" || c.State == "restarting" || c.State == "paused"
}

// MissingContainers reports whether a service of the stack has fewer containers than its compose files ask for.
func (x *Executor) MissingContainers(ctx context.Context, st stacks.Stack, log Logger) (bool, error) {
	want, err := x.wantedContainers(ctx, st, log)
	if err != nil {
		return false, err
	}
	cs, err := x.Ps(ctx, st, log)
	if err != nil {
		return false, err
	}
	for _, c := range cs {
		if isOwn(c) {
			want[c.Service]--
		}
	}
	for _, left := range want {
		if left > 0 {
			return true, nil
		}
	}
	return false, nil
}

// wantedContainers returns how many containers the compose files ask for, by service.
func (x *Executor) wantedContainers(ctx context.Context, st stacks.Stack, log Logger) (map[string]int, error) {
	c, err := x.command(st, st.Name, maxPSOutput, "config", "--format", "json")
	if err != nil {
		return nil, err
	}
	// The resolved configuration holds secret values, so it is read from standard output and never logged.
	buf := &limitBuffer{limit: maxPSOutput}
	c.Stdout = buf
	if _, err := x.run(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "config"); err != nil {
		return nil, err
	}
	var config struct {
		Services map[string]struct {
			Scale  *int `json:"scale"`
			Deploy struct {
				Replicas *int `json:"replicas"`
			} `json:"deploy"`
		} `json:"services"`
	}
	if buf.over || json.Unmarshal(buf.b.Bytes(), &config) != nil {
		return nil, errors.New("docker compose config: unexpected output")
	}
	want := make(map[string]int, len(config.Services))
	for name, s := range config.Services {
		want[name] = 1
		switch {
		case s.Scale != nil:
			want[name] = *s.Scale
		case s.Deploy.Replicas != nil:
			want[name] = *s.Deploy.Replicas
		}
	}
	return want, nil
}
