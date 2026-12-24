package compose

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// A stack with active Traefik labels gets a network with the proxy of its own, as one with a route does. Its services
// join through a compose file of qhost at every rollout. The proxy joins at run time, once the containers are there:
// its compose files stay as they are, so a rollout of an app never makes the proxy container anew. Docker keeps such
// a connection over a restart of the container, of Docker and of the host. A container of the proxy that was made anew
// gets its connections back from what the engine has: after its own rollout, and when it asks for the containers, see
// SyncProxy. So nothing but the containers says which networks the proxy needs, and no record can go stale.

const (
	enableLabel  = "traefik.enable"
	serviceLabel = "com.docker.compose.service"
	oneOffLabel  = "com.docker.compose.oneoff"
)

// proxyMu keeps two rollouts from working on the networks of the proxy at once: each reads the containers and then acts.
var proxyMu sync.Mutex

func (x *Executor) isProxy(st stacks.Stack) bool {
	return x.ProxyDir != "" && filepath.Clean(st.Dir) == filepath.Clean(x.ProxyDir)
}

// withLabels returns st as Up starts it: with the file that joins its services with active labels, when the proxy reads
// them. settle brings the proxy in line once the containers run; what fails there is a line of the log and no reason to
// take a stack back that works.
func (x *Executor) withLabels(ctx context.Context, st stacks.Stack, log Logger) (out stacks.Stack, settle func(), err error) {
	none := func() {}
	if x.ProxyDir == "" || x.Joins == nil || st.Err != nil {
		return st, none, nil
	}
	if x.isProxy(st) {
		return st, func() { logProxy(log, x.SyncProxy(ctx, log)) }, nil
	}
	had := x.Joins.HasLabels(st)
	on, err := routes.LabelsOn(x.ProxyDir)
	if err != nil {
		log.Printf("the configuration of the proxy cannot be read, so its networks stay as they are: %v", err)
		on = had
	}
	var services []appnet.LabelService
	if on {
		if services, err = x.labelServices(ctx, st, log); err != nil {
			return st, none, err
		}
	}
	if len(services) == 0 {
		if had {
			return st, func() { x.dropLabels(ctx, st, log) }, nil
		}
		return st, none, nil
	}
	if out, err = x.Joins.WithLabels(st, services); err != nil {
		return st, none, err
	}
	return out, func() { logProxy(log, x.SyncProxy(ctx, log)) }, x.ensureNetworksOf(ctx, st, log, st.Name)
}

// labelServices finds the services whose labels are active and that name no network of their own for the proxy, from the
// configuration as Compose resolves it.
func (x *Executor) labelServices(ctx context.Context, st stacks.Stack, log Logger) ([]appnet.LabelService, error) {
	raw, err := x.renderConfig(ctx, st, log)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Services map[string]struct {
			Labels   map[string]string          `json:"labels"`
			Networks map[string]json.RawMessage `json:"networks"`
			Mode     string                     `json:"network_mode"`
		} `json:"services"`
		Networks map[string]struct {
			Name string `json:"name"`
		} `json:"networks"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, errors.New("docker compose config: unexpected output")
	}
	net := appnet.NetworkName(st.Name)
	var out []appnet.LabelService
	for _, name := range slices.Sorted(maps.Keys(cfg.Services)) {
		s := cfg.Services[name]
		own := s.Labels[appnet.NetworkLabel]
		switch {
		case s.Labels[enableLabel] != "true":
			continue
		case own != "" && own != net:
			log.Printf("the Traefik labels of service %s name a network themselves, so qhost joins it to none", name)
			continue
		case s.Mode != "":
			log.Printf("service %s has Traefik labels but no network of its own (network_mode), so qhost joins it to none", name)
			continue
		}
		ls := appnet.LabelService{Name: name}
		for key := range s.Networks {
			ls.Default = ls.Default || key == "default"
			ls.Joined = ls.Joined || cfg.Networks[key].Name == net
		}
		out = append(out, ls)
	}
	return out, nil
}

// proxyContainer is a container of the proxy, running or not, with the names of its networks.
type proxyContainer struct {
	id       string
	networks []string
}

func (x *Executor) proxyContainers(ctx context.Context, log Logger) ([]proxyContainer, error) {
	lines, err := x.stdoutLines(ctx, log, x.engineCall("ps", "-a", "--no-trunc", "--filter", "label="+workingDirLabel+"="+x.ProxyDir,
		"--filter", "label="+serviceLabel+"=traefik", "--filter", "label="+oneOffLabel+"=False", "--format", "{{.ID}}\t{{.Networks}}"), "docker ps")
	if err != nil {
		return nil, err
	}
	var out []proxyContainer
	for _, line := range lines {
		id, networks, _ := strings.Cut(line, "\t")
		if !containerID.MatchString(id) {
			return nil, errors.New("docker ps: unexpected output")
		}
		out = append(out, proxyContainer{id, strings.Split(networks, ",")})
	}
	return out, nil
}

// labelNetworks are the proxy networks of the stacks that have a container with active labels in them.
func (x *Executor) labelNetworks(ctx context.Context, log Logger) ([]string, error) {
	lines, err := x.stdoutLines(ctx, log, x.engineCall("ps", "-a", "--filter", "label="+enableLabel+"=true",
		"--format", "{{.Label \""+projectLabel+"\"}}\t{{.Label \""+appnet.NetworkLabel+"\"}}\t{{.Networks}}"), "docker ps")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range lines {
		f := strings.Split(line, "\t")
		// The labels are data of the stacks: a container only ever speaks for the network of its own project.
		if len(f) != 3 || !projectName.MatchString(f[0]) {
			continue
		}
		if net := appnet.NetworkName(f[0]); f[1] == net && slices.Contains(strings.Split(f[2], ","), net) {
			out = append(out, net)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// SyncProxy joins the proxy, running or stopped, to the network of each stack with active labels that it is not in. It
// never disconnects it, and it does nothing while the proxy does not read labels or has no container.
func (x *Executor) SyncProxy(ctx context.Context, log Logger) error {
	if x.ProxyDir == "" {
		return nil
	}
	if on, err := routes.LabelsOn(x.ProxyDir); err != nil || !on {
		return err
	}
	proxyMu.Lock()
	defer proxyMu.Unlock()
	proxies, err := x.proxyContainers(ctx, log)
	if err != nil || len(proxies) == 0 {
		return err
	}
	want, err := x.labelNetworks(ctx, log)
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range proxies {
		for _, net := range want {
			if slices.Contains(p.networks, net) {
				continue
			}
			res, err := x.runNamed(ctx, log, x.engineCall("network", "connect", net, p.id), orDefault(x.PSTimeout, DefaultPSTimeout), "docker network connect")
			if err != nil {
				errs = append(errs, withFirstLine(err, res.Output))
			}
		}
	}
	return errors.Join(errs...)
}

func logProxy(log Logger, err error) {
	if err != nil {
		log.Printf("the proxy and the networks of the stacks with Traefik labels are not in line, the next rollout tries again: %v", err)
	}
}

// dropLabels ends the join for labels that st no longer has, after its containers left: the proxy leaves the network, and
// the network goes unless a route or a container still needs it.
func (x *Executor) dropLabels(ctx context.Context, st stacks.Stack, log Logger) {
	needed, err := x.leaveProxy(ctx, st, log)
	if err == nil && !needed {
		err = x.removeUnused(ctx, st, log)
	}
	if err == nil {
		err = x.Joins.RemoveLabels(st)
	}
	logProxy(log, err)
}

// ForgetLabels ends the join for the labels of a stack that is removed. Its network is for RemoveProxyNetwork to remove.
func (d *Deployer) ForgetLabels(ctx context.Context, st stacks.Stack, log Logger) error {
	if !d.Exec.Joins.HasLabels(st) {
		return nil
	}
	if _, err := d.Exec.leaveProxy(ctx, st, log); err != nil {
		return err
	}
	return d.Exec.Joins.RemoveLabels(st)
}

// leaveProxy takes the proxy out of the network of st, unless its compose files name the network for a route: needed.
// A stopped container leaves too, because it would not start again once the network is gone.
func (x *Executor) leaveProxy(ctx context.Context, st stacks.Stack, log Logger) (needed bool, err error) {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	net := appnet.NetworkName(st.Name)
	routed, err := x.routeNetworks()
	if err != nil || slices.Contains(routed, net) {
		return true, err
	}
	proxies, err := x.proxyContainers(ctx, log)
	if err != nil {
		return false, err
	}
	for _, p := range proxies {
		if !slices.Contains(p.networks, net) {
			continue
		}
		res, err := x.runNamed(ctx, log, x.engineCall("network", "disconnect", net, p.id), orDefault(x.PSTimeout, DefaultPSTimeout), "docker network disconnect")
		if err != nil {
			return false, withFirstLine(err, res.Output)
		}
	}
	return false, nil
}

// routeNetworks are the networks that the compose files of the proxy name, which qhost writes for the routes.
func (x *Executor) routeNetworks() ([]string, error) {
	var files []string
	for _, f := range []string{"compose.yaml", routes.OverrideFile} {
		_, err := os.Lstat(filepath.Join(x.ProxyDir, f))
		if err == nil {
			files = append(files, f)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	view, err := stacks.ReadNetworks(x.ProxyDir, files)
	return slices.Collect(maps.Values(view.External)), err
}

// removeUnused removes the network that qhost made for st when nothing joins it any more: no route, whose join can wait
// for its rollout, and no container, stopped ones included.
func (x *Executor) removeUnused(ctx context.Context, st stacks.Stack, log Logger) error {
	status, err := x.Joins.Status(st)
	if err != nil || len(status.Working()) > 0 {
		return err
	}
	name := appnet.NetworkName(st.Name)
	made, err := x.networkExists(ctx, st, log, name, "label="+proxyNetworkLabel+"="+st.Name)
	if err != nil || !made {
		return err
	}
	users, err := x.stdoutLines(ctx, log, x.engineCall("ps", "-a", "--filter", "network="+name, "--format", "{{.ID}}"), "docker ps")
	if err != nil || len(users) > 0 {
		return err
	}
	return x.remove(ctx, log, removeLimit, "network rm", []string{name}, "network", "rm")
}
