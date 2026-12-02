package compose

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Labels Compose puts on its containers.
const (
	labelProject = "com.docker.compose.project"
	labelService = "com.docker.compose.service"
)

// ContainerReader lists and inspects the containers of the engine; *docker.Client implements it.
type ContainerReader interface {
	Inspector
	List(ctx context.Context) ([]docker.Container, error)
}

// targets returns the URLs one request of the HTTP check h goes to. A check with a URL has that one. A check
// with a service has one URL per running container of the service in the project, resolved now to the address
// the container has: its address in a network of the system engine (127.0.0.1 with network_mode: host), the
// published host port of a rootless engine. The errors name the reason and nothing the engine answered.
func (k *Checker) targets(ctx context.Context, project string, h stacks.HTTPCheck) ([]string, error) {
	if h.Service == "" {
		return []string{h.URL}, nil
	}
	if k.Containers == nil {
		return nil, errors.New("the container engine cannot be asked for the address of the service")
	}
	all, err := k.Containers.List(ctx)
	if err != nil {
		return nil, errors.New("the containers of the engine cannot be listed")
	}
	var out []string
	for _, c := range all {
		if c.Labels[labelProject] != project || c.Labels[labelService] != h.Service || c.State != "running" {
			continue
		}
		d, err := k.Containers.Inspect(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("a container of service %s cannot be inspected", h.Service)
		}
		host, err := containerHost(d, h.Port, k.Rootless)
		if err != nil {
			return nil, fmt.Errorf("service %s: %w", h.Service, err)
		}
		out = append(out, checkURL(h, host))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("service %s has no running container", h.Service)
	}
	return out, nil
}

// containerHost is the host and port the checks of a container's port go to.
func containerHost(d docker.Details, port int, rootless bool) (string, error) {
	if rootless {
		for _, p := range d.Ports {
			if p.PrivatePort == port && p.PublicPort > 0 && (p.Protocol == "" || p.Protocol == "tcp") {
				host := p.HostIP
				if host == "" || host == "0.0.0.0" || host == "::" {
					host = "127.0.0.1"
				}
				return net.JoinHostPort(host, strconv.Itoa(p.PublicPort)), nil
			}
		}
		return "", fmt.Errorf("port %d is not published, which a rootless engine needs", port)
	}
	var nets []docker.Network
	for _, n := range d.Networks {
		if n.Name == "host" {
			return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil
		}
		if n.IPAddress != "" {
			nets = append(nets, n)
		}
	}
	if len(nets) == 0 {
		return "", errors.New("the container has no network address")
	}
	// The network with the first name keeps the choice the same from one check to the next.
	first := slices.MinFunc(nets, func(a, b docker.Network) int { return strings.Compare(a.Name, b.Name) })
	return net.JoinHostPort(first.IPAddress, strconv.Itoa(port)), nil
}

// checkURL is the address of a check with a service on host (host:port).
func checkURL(h stacks.HTTPCheck, host string) string {
	scheme, path := h.Scheme, h.Path
	if scheme == "" {
		scheme = stacks.SchemeHTTP
	}
	if path == "" {
		path = "/"
	}
	return scheme + "://" + host + path
}
