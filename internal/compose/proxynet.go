package compose

import (
	"bytes"
	"context"
	"fmt"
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

// EnsureProxyNetwork makes the external network of the proxy join of st when st has one and the engine lacks
// the network, which Compose does not create for an external network. A stack without a join, or whose file
// cannot join any more, causes no call at all.
func (x *Executor) EnsureProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) error {
	if x.Joins == nil || st.Err != nil {
		return nil
	}
	status, err := x.Joins.Status(st)
	if err != nil {
		return fmt.Errorf("stack %s: %w", st.Name, err)
	}
	if status.State == appnet.StateNone || status.Problem != "" {
		return nil
	}
	ok, err := x.networkExists(ctx, st, log, status.Network)
	if err != nil || ok {
		return err
	}
	log.Printf("creating the network %s that joins the proxy and stack %s", status.Network, st.Name)
	c := x.networkCall(st, "create", "--label", proxyNetworkLabel+"="+st.Name, status.Network)
	_, err = x.runNamed(ctx, log, c, orDefault(x.PSTimeout, DefaultPSTimeout), "docker network create")
	return err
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
// whether the network was there.
func (x *Executor) RemoveProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) (found bool, note string, err error) {
	name := appnet.NetworkName(st.Name)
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
