package compose

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// CreateServices creates the containers of the named services of the stack with its networks and volumes, without
// starting them and without the services they depend on.
func (d *Deployer) CreateServices(ctx context.Context, st stacks.Stack, services []string, log Logger) error {
	words := append([]string{"up", "--no-start", "--no-deps", "--"}, services...)
	return d.Exec.pulling(ctx, st, log, orDefault(d.Exec.UpTimeout, DefaultUpTimeout), "up --no-start", words...)
}

// CreateStack creates every container of the stack with its networks and volumes, also the external networks of the
// proxy, as Up does, without starting anything.
func (d *Deployer) CreateStack(ctx context.Context, st stacks.Stack, log Logger) error {
	if err := d.Exec.EnsureProxyNetwork(ctx, st, log); err != nil {
		return err
	}
	return d.Exec.pulling(ctx, st, log, orDefault(d.Exec.UpTimeout, DefaultUpTimeout), "up --no-start", "up", "--no-start")
}

// ExistingVolumes returns those of names the engine has a volume of.
func (d *Deployer) ExistingVolumes(ctx context.Context, names []string, log Logger) ([]string, error) {
	have, err := d.Exec.stdoutLines(ctx, log, d.Exec.engineCall("volume", "ls", "--format", "{{.Name}}"), "docker volume ls")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !slices.Contains(have, n) }), nil
}
