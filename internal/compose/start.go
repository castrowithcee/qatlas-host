package compose

import (
	"context"
	"encoding/json"
	"errors"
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

// Create creates the missing containers and networks of the stack and starts all. Existing containers are not
// recreated, also when their configuration differs, and only an image that is not on the host is pulled.
func (x *Executor) Create(ctx context.Context, st stacks.Stack, log Logger) error {
	if err := x.EnsureProxyNetwork(ctx, st, log); err != nil {
		return err
	}
	return x.pulling(ctx, st, log, orDefault(x.UpTimeout, DefaultUpTimeout), "up", "up", "-d", "--no-recreate", "--pull", "missing")
}

// MissingContainers reports whether a service of the stack has fewer containers than its compose files ask for.
func (x *Executor) MissingContainers(ctx context.Context, st stacks.Stack, log Logger) (bool, error) {
	c, err := x.command(st, st.Name, maxPSOutput, "config", "--format", "json")
	if err != nil {
		return false, err
	}
	// The resolved configuration holds secret values, so it is read from standard output and never logged.
	buf := &limitBuffer{limit: maxPSOutput}
	c.Stdout = buf
	if _, err := x.run(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "config"); err != nil {
		return false, err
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
		return false, errors.New("docker compose config: unexpected output")
	}
	cs, err := x.Ps(ctx, st, log)
	if err != nil {
		return false, err
	}
	have := map[string]int{}
	for _, c := range cs {
		// A container of "compose run" is none of the service's own.
		if !strings.Contains(c.Labels, "com.docker.compose.oneoff=True") {
			have[c.Service]++
		}
	}
	for name, s := range config.Services {
		want := 1
		switch {
		case s.Scale != nil:
			want = *s.Scale
		case s.Deploy.Replicas != nil:
			want = *s.Deploy.Replicas
		}
		if have[name] < want {
			return true, nil
		}
	}
	return false, nil
}
