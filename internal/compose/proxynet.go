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

// networkExists tells whether the engine has a network of exactly this name.
func (x *Executor) networkExists(ctx context.Context, st stacks.Stack, log Logger, name string) (bool, error) {
	c := x.networkCall(st, "ls", "--filter", "name=^"+name+"$", "--format", "{{.Name}}")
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

// RemoveProxyNetwork removes the proxy network of st when the engine has it. A container that is still
// connected to it, usually the proxy, keeps the network: that is no error, note then says so and what to do.
// note is empty when the network is gone or was never there.
func (x *Executor) RemoveProxyNetwork(ctx context.Context, st stacks.Stack, log Logger) (note string, err error) {
	name := appnet.NetworkName(st.Name)
	ok, err := x.networkExists(ctx, st, log, name)
	if err != nil || !ok {
		return "", err
	}
	res, err := x.runNamed(ctx, log, x.networkCall(st, "rm", name), orDefault(x.PSTimeout, DefaultPSTimeout), "docker network rm")
	if err != nil && bytes.Contains(bytes.ToLower(res.Output), []byte("active endpoints")) {
		return fmt.Sprintf("The network %s stays because a container is still connected to it, usually the proxy. "+
			"Disconnect that container, then remove the network with 'docker network rm %s'.", name, name), nil
	}
	return "", err
}
