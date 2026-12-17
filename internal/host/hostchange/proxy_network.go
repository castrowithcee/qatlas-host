package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// Both reverse proxy recipes fix the subnet of their default network (routes.ProxySubnet), so Docker lets only one such
// network exist. Removing a proxy takes its network away, and an install of the other proxy takes a network that an
// earlier removal left behind away too, when it holds no container and a proxy recipe made it.

const (
	// partProxyNetwork removes the network a removed proxy left behind; it has no undo, the next start makes it again.
	partProxyNetwork = "proxy-network"

	composeProjectLabelKey = "com.docker.compose.project"
	composeNetworkLabelKey = "com.docker.compose.network"
)

// dockerNetwork is what the install needs to know of a network of Docker.
type dockerNetwork struct {
	ID         string
	Name       string
	Project    string
	Key        string
	Containers int
	Subnets    []string
}

// listDockerNetworks reads every network of Docker; tests replace it.
var listDockerNetworks = func(ctx context.Context) ([]dockerNetwork, error) {
	docker := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("cannot read the networks of Docker: docker %s: %w", args[0]+" "+args[1], err)
		}
		return out, nil
	}
	ids, err := docker("network", "ls", "--quiet", "--no-trunc")
	if err != nil {
		return nil, err
	}
	out, err := docker(append([]string{"network", "inspect", "--format", "{{json .}}", "--"}, strings.Fields(string(ids))...)...)
	if err != nil {
		return nil, err
	}
	var nets []dockerNetwork
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var raw struct {
			ID         string
			Name       string
			Labels     map[string]string
			Containers map[string]json.RawMessage
			IPAM       struct{ Config []struct{ Subnet string } }
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, fmt.Errorf("cannot read the networks of Docker: %w", err)
		}
		n := dockerNetwork{ID: raw.ID, Name: raw.Name, Project: raw.Labels[composeProjectLabelKey], Key: raw.Labels[composeNetworkLabelKey], Containers: len(raw.Containers)}
		for _, c := range raw.IPAM.Config {
			n.Subnets = append(n.Subnets, c.Subnet)
		}
		nets = append(nets, n)
	}
	return nets, nil
}

// leftoverProxyNetwork finds the network that holds the subnet of the proxy network and is not the one the target makes
// itself. It returns the network to remove, or a refusal for one that is not qhost's to remove: a network of another
// origin, or one with containers in it.
func leftoverProxyNetwork(nets []dockerNetwork, target proxy) (*dockerNetwork, error) {
	want := netip.MustParsePrefix(routes.ProxySubnet)
	for _, n := range nets {
		if !hasSubnet(n, want) || (n.Project == target.recipe && n.Key == "default") {
			continue
		}
		if _, ours := proxyOf(n.Project); !ours || n.Key != "default" {
			return nil, Refusef("the Docker network %s uses %s, the network of the reverse proxy %s, and qhost did not make it. "+
				"Remove it yourself if nothing needs it (docker network rm %s) or change its range, then try again. qhost changed nothing",
				n.Name, routes.ProxySubnet, target.title, n.Name)
		}
		if n.Containers > 0 {
			return nil, Refusef("the Docker network %s of the removed proxy %s still has %d container(s) in it and uses %s, which %s needs. "+
				"Stop or remove them (docker ps --filter network=%s), then try again. qhost changed nothing", n.Name, n.Project, n.Containers, routes.ProxySubnet, target.title, n.Name)
		}
		n := n
		return &n, nil
	}
	return nil, nil
}

func hasSubnet(n dockerNetwork, want netip.Prefix) bool {
	for _, s := range n.Subnets {
		if p, err := netip.ParsePrefix(s); err == nil && p.Overlaps(want) {
			return true
		}
	}
	return false
}

// leftoverNetworkPart makes room for the network of the proxy to install: a network that an earlier removal of the other
// proxy left, without containers, is removed. Anything else on the range refuses before a file is written.
func leftoverNetworkPart(target proxy) recipePart {
	var found *dockerNetwork
	other := traefikProxy
	if target.recipe == other.recipe {
		other = caddyProxy
	}
	return recipePart{partProxyNetwork, Plan{
		Sentence: fmt.Sprintf("If a network of %s that was removed earlier is left on this host and no container is in it, remove it with 'docker network rm', "+
			"because it holds the range %s of the network of %s. A network that a container uses, or that qhost did not make, is never removed: the install refuses instead.",
			other.title, routes.ProxySubnet, target.title),
		Commands: []Command{{Argv: []string{"docker", "network", "rm", other.recipe + "_default"}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			nets, err := listDockerNetworks(ctx)
			if err != nil {
				return nil, err
			}
			found, err = leftoverProxyNetwork(nets, target)
			return json.RawMessage("{}"), err
		},
		Resolve: func(context.Context) ([]Command, error) {
			if found == nil {
				return nil, nil
			}
			return []Command{{Argv: []string{"docker", "network", "rm", "--", found.ID}}}, nil
		},
	}}
}

// proxyDownPart takes the containers and the network of a proxy away with 'docker compose down' (no -v: volumes stay).
// A stack without its compose file has nothing to take down.
func proxyDownPart(p proxy, sentence string) recipePart {
	down := Command{Argv: []string{"docker", "compose", "--project-directory", p.stackDir(), "down", "--remove-orphans"}}
	return recipePart{partProxyDown, Plan{
		Sentence: sentence,
		Commands: []Command{down},
		Resolve: func(context.Context) ([]Command, error) {
			if !p.installed() {
				return nil, nil
			}
			return []Command{down}, nil
		},
	}}
}

// proxyRemoveParts are the parts of a removal of a proxy recipe: the stack stops, its containers and network go before its
// files do, because 'docker compose down' reads them. The undo puts the files back and starts the stack again.
func proxyRemoveParts(rec recipe.Recipe, p proxy) []recipePart {
	parts := stackRemoveParts(rec)
	capture := parts[0].plan.Capture
	parts[0].plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		raw, err := capture(ctx)
		if err != nil {
			return nil, err
		}
		var st stackHeadState
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		st.Start = true
		return json.Marshal(st)
	}
	down := proxyDownPart(p, fmt.Sprintf("Take the containers and the network of %s away with 'docker compose down' (no -v: volumes stay), so that its "+
		"network range is free for the other reverse proxy.", p.title))
	return append([]recipePart{parts[0], down}, parts[1:]...)
}

// stackOrProxyInstallParts are the parts of the install of a container recipe; a reverse proxy gets the part that clears
// a network left behind after the part that binds the source, because that one refuses a host without Docker first. Its
// commit also starts a run: a proxy that was removed or switched away comes back with the files of its last run, and
// such a commit alone starts none.
func (a recipeActions) stackOrProxyInstallParts(rec recipe.Recipe, values map[string]string, enable bool) ([]recipePart, error) {
	parts, err := a.stackInstallParts(rec, values, enable)
	p, isProxy := proxyOf(rec.Name)
	if !isProxy || err != nil {
		return parts, err
	}
	for i := range parts {
		if parts[i].kind == partStackCommit {
			parts[i].plan.Sentence += fmt.Sprintf(" A run of %s is started too, because a commit of files equal to those of its last run starts none.", p.title)
			parts[i].plan.Commands = append(parts[i].plan.Commands, Command{Argv: []string{stepRouteApply, "start", p.recipe}, Builtin: true})
		}
	}
	return append(parts[:1:1], append([]recipePart{leftoverNetworkPart(p)}, parts[1:]...)...), nil
}
