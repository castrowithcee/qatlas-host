package routefound

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// collector gathers what one search reads.
type collector struct {
	res   Result
	found []*Found
	// instances are the containers with labels, and the services of the stacks that have no container.
	instances []*instance
	// traefiks are the running containers of a Traefik.
	traefiks []control.ContainerDetail
	// unread are the engines with a running container that could not be read; all says that no list of them could be.
	unread map[string]bool
	all    bool
}

func (c *collector) note(format string, args ...any) {
	c.res.Notes = append(c.res.Notes, fmt.Sprintf(format, args...))
}

func (c *collector) add(f Found) *Found {
	i := slices.IndexFunc(c.found, func(o *Found) bool {
		return o.Engine == f.Engine && o.Stack == f.Stack && o.Service == f.Service && o.Router == f.Router && o.Proxy == f.Proxy &&
			(f.Stack != "" || o.Container == f.Container) &&
			// Compose fills in the variables of its file, so the container has another text of the same rule.
			(o.Rule == f.Rule || f.InCompose && strings.Contains(f.Rule, "$"))
	})
	if i < 0 {
		c.found = append(c.found, &f)
		return &f
	}
	old := c.found[i]
	old.InCompose, old.Running = old.InCompose || f.InCompose, old.Running || f.Running
	old.Container = cmp.Or(f.Container, old.Container)
	return old
}

func (c *collector) containers(ctx context.Context, src Source) {
	groups, err := src.Containers(ctx)
	if err != nil {
		c.note("the containers could not be read: %v", err)
		c.all = true
		return
	}
	read := 0
	for _, g := range groups {
		for _, s := range g.Containers {
			if s.EngineState != "running" {
				continue
			}
			if read == maxContainers {
				c.note("only the first %d running containers were read", maxContainers)
				c.all = true
				return
			}
			read++
			d, err := src.Container(ctx, s.Name)
			if err != nil {
				c.note("the labels of container %s could not be read: %v", s.Name, err)
				c.unread[engineOf(g.Engine)] = true
				continue
			}
			c.container(d)
		}
	}
}

func (c *collector) container(d control.ContainerDetail) {
	if imageName(d.Image) == "traefik" || isOwnProxy(d) {
		c.traefiks = append(c.traefiks, d)
	}
	found := append(Parse(d.Labels), ParseCaddy(d.Labels)...)
	if cf := CaddyContainer(d); cf != nil {
		found = append(found, *cf)
	}
	for _, f := range found {
		f.Stack, f.Service, f.Container, f.Engine, f.Running = d.Project, d.Labels[serviceLabel], d.Name, engineOf(d.Engine), true
		c.add(f)
	}
	i := newInstance(d.Labels)
	i.stack, i.service, i.container, i.engine, i.health = d.Project, d.Labels[serviceLabel], d.Name, engineOf(d.Engine), d.Health
	for _, p := range d.Ports {
		i.ports = append(i.ports, p.PrivatePort)
	}
	slices.Sort(i.ports)
	i.ports = slices.Compact(i.ports)
	for _, n := range d.Networks {
		i.networks = append(i.networks, n.Name)
	}
	c.instances = append(c.instances, i)
}

func (c *collector) stacks(ctx context.Context, src Source) {
	lists, err := src.Stacks(ctx)
	if err != nil {
		c.note("the stacks could not be read: %v", err)
		return
	}
	loaded := map[string][]stacks.Stack{}
	for _, l := range lists {
		for _, info := range l.Stacks {
			if info.Error != "" {
				continue
			}
			if _, ok := l.StackDir(info.Name); !ok {
				continue
			}
			root := cmp.Or(info.SourceDir, l.Dir)
			list, ok := loaded[root]
			if !ok {
				list, err = stacks.Load(root)
				if err != nil {
					c.note("the stack folder %s could not be read: %v", root, err)
				}
				loaded[root] = list
			}
			for _, st := range list {
				if st.Name == info.Name && st.Err == nil {
					c.stack(st, c.engineOfStack(info))
				}
			}
		}
	}
}

// engineOfStack is the engine of a stack. A deploy service asked alone does not name its own, but its containers do.
func (c *collector) engineOfStack(info control.StackInfo) string {
	if info.Engine == "" && len(c.instances) > 0 && !slices.ContainsFunc(c.instances, func(i *instance) bool { return i.engine != c.instances[0].engine }) {
		return c.instances[0].engine
	}
	return engineOf(info.Engine)
}

func (c *collector) stack(st stacks.Stack, engine string) {
	labels, err := stacks.ReadLabels(st.Dir, st.ComposeFiles)
	if err != nil {
		c.note("the compose files of %s could not be read: %v", st.Name, err)
		return
	}
	for _, svc := range sortedKeys(labels) {
		c.service(instance{stack: st.Name, service: svc, engine: engine, labels: labels[svc]})
	}
}

// service adds what the compose files say of a service, next to what its containers have. Routers that no container has
// are kept as an instance that is not there.
func (c *collector) service(of instance) {
	var running []*instance
	for _, i := range c.instances {
		if i.absent == "" && i.engine == of.engine && i.stack == of.stack && i.service == of.service {
			running = append(running, i)
		}
	}
	missing := map[string]string{}
	for _, read := range append(Parse(of.labels), ParseCaddy(of.labels)...) {
		read.Stack, read.Service, read.Engine, read.InCompose = of.stack, of.service, of.engine, true
		f := c.add(read)
		switch {
		case f.Proxy != "":
		case !f.Running:
			missing[routerLabel(f.Router)] = f.Rule
		case changed(of.labels, running):
			add(&f.Status.Hints, reason(LabelsChanged))
		}
	}
	if len(missing) == 0 {
		return
	}
	delete(missing, routerLabel(""))
	if enable, ok := of.labels[enableLabel]; ok {
		missing[enableLabel] = enable
	}
	i := newInstance(missing)
	i.stack, i.service, i.engine, i.absent = of.stack, of.service, of.engine, NotRunning
	if len(running) > 0 {
		i.absent = NotRolledOut
	}
	c.instances = append(c.instances, i)
}

func routerLabel(name string) string { return "traefik.http.routers." + name + ".rule" }

// changed says that the compose file gives a label for Traefik another value than the containers have. A label that is
// gone from it does not count, because it can come from a file that is not read here.
func changed(labels map[string]string, running []*instance) bool {
	for k, v := range labels {
		if strings.HasPrefix(k, "traefik.") && !strings.Contains(v, "$") &&
			slices.ContainsFunc(running, func(i *instance) bool { return i.labels[k] != v && !opaque(i.labels[k]) }) {
			return true
		}
	}
	return false
}

// judge gives each router of Traefik labels its status, and each domain that no Traefik was asked about the same one.
func (c *collector) judge() {
	c.judgeRouters()
	for _, f := range c.found {
		if f.Status.State == "" || len(f.Status.Domains) > 0 {
			continue
		}
		for _, d := range f.Domains() {
			f.Status.Domains = append(f.Status.Domains, DomainStatus{clip(d), f.Status.State, f.Status.Reasons})
		}
	}
}

// judgeRouters takes the status of a router from the Traefik where it stands best.
func (c *collector) judgeRouters() {
	for _, p := range c.proxies() {
		labels, files := p.judge(c.instances, c.all || c.unread[p.engine])
		c.res.proxies = append(c.res.proxies, judged{p, labels, files})
		for _, l := range labels {
			c.apply(l.from, l.name, l.def, l.status)
		}
	}
	if len(c.res.proxies) > 0 {
		return
	}
	for _, i := range c.instances {
		s := c.withoutProxy(i)
		for _, f := range c.found {
			if f.Proxy == "" && f.Status.State == "" && f.Engine == i.engine && f.Stack == i.stack && f.Service == i.service {
				s.Hints = f.Status.Hints
				f.Status = s
			}
		}
	}
}

func (c *collector) withoutProxy(i *instance) Status {
	switch enable, set := i.labels[enableLabel]; {
	case set && strings.EqualFold(enable, "false"):
		return Status{State: StateInactive, Reasons: []Reason{reason(Disabled)}}
	case caddyLeads():
		return Status{State: StateInactive, Reasons: []Reason{reason(CaddyProxy)}}
	case c.all || len(c.unread) > 0:
		return Status{State: StateUnknown, Reasons: []Reason{reason(Unread)}}
	}
	return Status{State: StateUnknown, Reasons: []Reason{reason(NoProxy)}}
}

func (c *collector) apply(i *instance, name string, def *router, s Status) {
	rule := ""
	if def != nil {
		rule = def.rule
	}
	for _, f := range c.found {
		if f.Proxy != "" || f.Engine != i.engine || f.Stack != i.stack || f.Service != i.service || i.stack == "" && f.Container != i.container ||
			f.Router != name && f.Router != "" || f.Rule != rule || f.Running != (i.absent == "") || stateRank[s.State] <= stateRank[f.Status.State] {
			continue
		}
		hints := f.Status.Hints
		f.Status = s
		f.Status.Hints = append(slices.Clone(s.Hints), slices.DeleteFunc(hints, func(r Reason) bool { return r.Code != LabelsChanged })...)
	}
}

// proxies are the Traefiks of this host, the one of qhost first.
func (c *collector) proxies() []*proxy {
	var own *control.ContainerDetail
	var out []*proxy
	for _, d := range c.traefiks {
		if isOwnProxy(d) {
			own = &d
		} else {
			out = append(out, otherProxy(d))
		}
	}
	p := ownProxy(own)
	if p == nil {
		return out
	}
	if own == nil && (c.all || c.unread[control.EngineSystem]) {
		p.running, p.unread = true, true
	}
	return append([]*proxy{p}, out...)
}
