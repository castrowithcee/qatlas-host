package compose

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// proxyNetworkLabel marks the networks qhost made for a stack's join, with the stack as its value.
const proxyNetworkLabel = "io.qhost.proxy-network"

// networkCall builds a docker call of the engine (not Compose) for the stack folder.
func (x *Executor) networkCall(st stacks.Stack, args ...string) Command {
	return Command{Name: dockerProgram, Args: append([]string{"network"}, args...), Dir: st.Dir, Env: x.Env}
}

// networkExists tells whether the engine has a network of exactly this name; each extra is one more filter.
func (x *Executor) networkExists(ctx context.Context, st stacks.Stack, log Logger, name string, extra ...string) (bool, error) {
	args := []string{"ls", "--filter", "name=^" + name + "$"}
	for _, f := range extra {
		args = append(args, "--filter", f)
	}
	c := x.networkCall(st, append(args, "--format", "{{.Name}}")...)
	res, err := x.runNamed(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "docker network ls")
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(res.Output), "\n") {
		if strings.TrimSpace(line) == name {
			return true, nil
		}
	}
	return false, nil
}

// EnsureProxyNetwork makes the external networks of the proxy that st needs and the engine lacks, which Compose does
// not create for an external network: the one of its own join, and, for the proxy stack itself, the network of each
// stack its compose files join (the file qhost writes for the routes). A stack that needs none causes no call at all.
func (x *Executor) EnsureProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) error {
	if x.Joins == nil || st.Err != nil {
		return nil
	}
	owners, err := x.proxyNetworkOwners(st)
	if err != nil {
		return err
	}
	return x.ensureNetworksOf(ctx, st, log, owners...)
}

// ensureNetworksOf makes the proxy networks of the stacks owners that the engine lacks, after one list for all of them:
// the proxy joins the network of every stack with a route.
func (x *Executor) ensureNetworksOf(ctx context.Context, st stacks.Stack, log Logger, owners ...string) error {
	if len(owners) == 0 {
		return nil
	}
	filter := "name=^" + appnet.NetworkName("")
	if len(owners) == 1 {
		filter = "name=^" + appnet.NetworkName(owners[0]) + "$"
	}
	there, err := x.lines(ctx, log, x.networkCall(st, "ls", "--filter", filter, "--format", "{{.Name}}"), "docker network ls")
	if err != nil {
		return err
	}
	for _, owner := range owners {
		if slices.Contains(there, appnet.NetworkName(owner)) {
			continue
		}
		if err := x.makeNetworkOf(ctx, st, log, owner); err != nil {
			return err
		}
	}
	return nil
}

// makeNetworkOf makes the proxy network of the stack owner.
func (x *Executor) makeNetworkOf(ctx context.Context, st stacks.Stack, log Logger, owner string) error {
	name := appnet.NetworkName(owner)
	log.Printf("creating the network %s that joins the proxy and stack %s", name, owner)
	c := x.networkCall(st, "create", "--label", proxyNetworkLabel+"="+owner, name)
	res, err := x.runNamed(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "docker network create")
	return explainAddressPools(string(res.Output), err)
}

// proxyNetworkOwners names the stacks whose proxy network st needs: its own when a service of it has a join that works, and
// every one its compose files declare as an external network.
func (x *Executor) proxyNetworkOwners(st stacks.Stack) ([]string, error) {
	status, err := x.Joins.Status(st)
	if err != nil {
		return nil, fmt.Errorf("stack %s: %w", st.Name, err)
	}
	var owners []string
	if len(status.Working()) > 0 {
		owners = append(owners, st.Name)
	}
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return nil, fmt.Errorf("stack %s: %w", st.Name, err)
	}
	for _, name := range view.External {
		if owner, ok := strings.CutPrefix(name, appnet.NetworkName("")); ok && owner != "" && !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	slices.Sort(owners)
	return owners, nil
}

// ProxyNetworkExists tells whether the engine has the proxy network of st.
func (x *Executor) ProxyNetworkExists(ctx context.Context, st stacks.Stack, log Logger) (bool, error) {
	return x.networkExists(ctx, st, log, appnet.NetworkName(st.Name))
}

// lines runs a docker call whose answer is one name per line and returns the names.
func (x *Executor) lines(ctx context.Context, log Logger, c Command, name string) ([]string, error) {
	res, err := x.runNamed(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), name)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(res.Output)), nil
}

// firstLine shortens the output of a failed call to the line that names the cause.
func firstLine(out []byte) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line
}

// RemoveProxyNetwork ends the join on the engine for st: it disconnects the containers of this stack (Compose
// project label) from its proxy network, then removes the network. It acts only on a network that qhost made
// for the stack (label). A foreign container, usually the proxy, is never disconnected; it keeps the network.
// That and a failed disconnect are no errors: the note says what is left and what to do. found tells
// whether the network was there. A network that the labels of the stack need stays as it is.
func (x *Executor) RemoveProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) (found bool, note string, err error) {
	name := appnet.NetworkName(st.Name)
	if x.Joins.HasLabels(st) {
		return false, "The network " + name + " stays, because services of the stack reach the proxy over it for their Traefik labels.", nil
	}
	ok, err := x.networkExists(ctx, st, log, name, "label="+proxyNetworkLabel+"="+st.Name)
	if err != nil || !ok {
		return false, "", err
	}
	own, err := x.lines(ctx, log, Command{Name: dockerProgram, Dir: st.Dir, Env: x.Env, Args: []string{"ps", "-a", "--filter", "network=" + name,
		"--filter", "label=com.docker.compose.project=" + st.Name, "--format", "{{.Names}}"}}, "docker ps")
	if err != nil {
		return true, "", err
	}
	var notes []string
	for _, c := range own {
		res, err := x.runNamed(ctx, log, x.networkCall(st, "disconnect", name, c), orDefault(x.PSTimeout, DefaultPSTimeout), "docker network disconnect")
		if err != nil {
			notes = append(notes, fmt.Sprintf("The container %s could not be disconnected from %s: %s %s", c, name, err, firstLine(res.Output)))
		}
	}
	res, err := x.runNamed(ctx, log, x.networkCall(st, "rm", name), orDefault(x.PSTimeout, DefaultPSTimeout), "docker network rm")
	if err != nil && bytes.Contains(bytes.ToLower(res.Output), []byte("active endpoints")) {
		who, _ := x.lines(ctx, log, x.networkCall(st, "inspect", "--format", "{{range .Containers}}{{.Name}}\n{{end}}", name), "docker network inspect")
		if len(who) == 0 {
			who = []string{"a container"}
		}
		notes = append(notes, fmt.Sprintf("The network %s stays because %s is still connected to it (the proxy, usually). "+
			"Disconnect it ('docker network disconnect %s <container>'), then remove the network with 'docker network rm %s'.",
			name, strings.Join(who, ", "), name, name))
		return true, strings.Join(notes, " "), nil
	}
	return true, strings.Join(notes, " "), err
}
