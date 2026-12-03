package compose

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// RuntimePorts reads the tcp ports of the first running container of each named service in the project: the
// ports of its image and of the compose file, with the information whether they are published. A service
// without a running container is left out. The errors name no text of the engine.
func RuntimePorts(ctx context.Context, r ContainerReader, project string, services []string) (map[string][]stacks.RuntimePort, error) {
	out := map[string][]stacks.RuntimePort{}
	if len(services) == 0 {
		return out, nil
	}
	all, err := r.List(ctx)
	if err != nil {
		return nil, errors.New("the containers of the engine cannot be listed")
	}
	for _, svc := range services {
		for _, c := range all {
			if c.Labels[labelProject] != project || c.Labels[labelService] != svc || c.State != "running" {
				continue
			}
			d, err := r.Inspect(ctx, c.ID)
			if err != nil {
				return nil, errors.New("a container of the stack cannot be inspected")
			}
			for _, p := range d.Ports {
				if p.Protocol == "" || p.Protocol == "tcp" {
					out[svc] = append(out[svc], stacks.RuntimePort{Port: p.PrivatePort, Published: p.PublicPort > 0})
				}
			}
			break
		}
	}
	return out, nil
}
