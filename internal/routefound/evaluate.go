package routefound

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

const (
	enableLabel  = "traefik.enable"
	networkLabel = "traefik.docker.network"
	projectLabel = "com.docker.compose.project"
	serviceLabel = "com.docker.compose.service"
)

// instance is one container with labels, or a service of a compose file without one.
type instance struct {
	stack, service, container, engine string
	labels                            map[string]string
	health                            string
	// ports are the numbers Traefik can choose from, in ascending order.
	ports    []int
	networks []string
	// absent is the reason a service of a compose file has no container with these labels.
	absent Code
	def    definition
	// other is a label for TCP, UDP or the certificates, which can bring routes or errors of its own.
	other string
}

func newInstance(labels map[string]string) *instance {
	i := &instance{labels: labels, def: define(labelEntries(labels), false)}
	for _, k := range sortedKeys(labels) {
		low := strings.ToLower(k)
		if strings.HasPrefix(low, "traefik.tcp.") || strings.HasPrefix(low, "traefik.udp.") || strings.HasPrefix(low, "traefik.tls.") {
			i.other = k
		}
		if strings.HasPrefix(low, "traefik.docker.") && !slices.Contains([]string{networkLabel, "traefik.docker.lbswarm"}, k) {
			i.def.unchecked = append(i.def.unchecked, k)
		}
	}
	return i
}

func (i *instance) owner() string { return ownerName(i.stack, i.service, i.container) }

// defaultService is the name Traefik gives the service of a container whose labels define none.
func (i *instance) defaultService() string {
	name := i.container
	if project, service := i.labels[projectLabel], i.labels[serviceLabel]; project != "" && service != "" {
		name = service + "_" + project
	}
	return strings.Join(strings.FieldsFunc(name, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) }), "-")
}

// verdict collects what speaks against a router. loaded says whether Traefik has it at all: one that it has takes its
// domain from others even when it does not work.
type verdict struct {
	loaded                   answer
	inactive, unknown, hints []Reason
}

func (v *verdict) fail(loaded answer, r Reason) {
	v.loaded = min(v.loaded, loaded)
	add(&v.inactive, r)
}
func (v *verdict) doubt(loaded answer, r Reason) {
	v.loaded = min(v.loaded, loaded)
	add(&v.unknown, r)
}

func add(list *[]Reason, r Reason) {
	if !slices.ContainsFunc(*list, func(o Reason) bool { return o.Code == r.Code && slices.Equal(o.Args, r.Args) }) {
		*list = append(*list, r)
	}
}

// clone keeps the routers of a container from sharing the lists of its verdict.
func (v verdict) clone() verdict {
	v.inactive, v.unknown, v.hints = slices.Clone(v.inactive), slices.Clone(v.unknown), slices.Clone(v.hints)
	return v
}

// admit judges what holds for all labels of a container. done says that nothing more can be said about its routers.
func (p *proxy) admit(i *instance) (v verdict, done bool) {
	v.loaded = yes
	if p.stopsAll(i, &v) {
		return v, true
	}
	if p.stale {
		v.doubt(maybe, reason(ProxyStale, p.name))
	}
	if p.static.constraints || p.static.otherOption {
		v.doubt(maybe, reason(ProxyConstraints, p.name))
	}
	switch ill := i.health == "unhealthy" || i.health == "starting"; {
	case ill && p.static.allowEmptyServices:
		v.doubt(yes, reason(Unhealthy, i.health))
	case ill:
		v.fail(no, reason(Unhealthy, i.health))
	}
	i.checkLabels(&v)
	p.network(i, &v)
	return v, false
}

// checkLabels judges the labels that count for the whole container: one that Traefik refuses costs it all of them.
func (i *instance) checkLabels(v *verdict) {
	for _, k := range i.def.invalid {
		v.fail(no, reason(LabelInvalid, k))
	}
	for _, k := range i.def.unchecked {
		v.doubt(maybe, reason(LabelUnchecked, k))
	}
	if i.other != "" && len(i.def.routers) > 0 {
		v.doubt(maybe, reason(LabelUnchecked, i.other))
	}
	for _, name := range i.services() {
		if len(i.ports) == 0 && (i.def.services[name] == nil || i.def.services[name].port == "") {
			v.fail(no, reason(PortMissing, name))
		}
	}
}

// stopsAll finds the reason that settles all routers of a container at once.
func (p *proxy) stopsAll(i *instance, v *verdict) bool {
	for _, code := range []func(*instance) Code{turnedOff, p.unavailable, p.refusesEnable, p.withoutLabels, p.notRolledOut} {
		switch c := code(i); c {
		case "":
			continue
		case ProxyUnread:
			v.doubt(maybe, reason(c, p.name))
		case ProxyIgnoresLabels:
			v.fail(no, reason(c, p.name))
		case Rootless:
			v.fail(no, reason(c, i.engine))
		case OtherEngine:
			v.fail(no, reason(c, i.engine, p.engine))
		default:
			v.fail(no, reason(c))
		}
		return true
	}
	return false
}

func turnedOff(i *instance) Code {
	if on, err := strconv.ParseBool(i.labels[enableLabel]); err == nil && !on {
		return Disabled
	}
	return ""
}

// unavailable says why the proxy reads no labels of this engine at all.
func (p *proxy) unavailable(i *instance) Code {
	switch {
	case p.engine != i.engine && p.own:
		return Rootless
	case p.engine != i.engine:
		return OtherEngine
	case p.own && !p.unread && !p.static.docker:
		return LabelsOff
	case !p.running:
		return ProxyDown
	case p.own && p.outdated:
		return ProxyOutdated
	}
	return ""
}

// refusesEnable judges traefik.enable as far as it does not take the configuration of the proxy.
func (p *proxy) refusesEnable(i *instance) Code {
	enable, set := i.labels[enableLabel]
	_, err := strconv.ParseBool(enable)
	switch {
	case i.absent != "" && strings.Contains(enable, "$"):
		return i.absent
	case !set && p.own:
		return EnableMissing
	case set && (err != nil || p.own && enable != "true"):
		return EnableValue
	}
	return ""
}

func (p *proxy) withoutLabels(i *instance) Code {
	_, set := i.labels[enableLabel]
	switch {
	case p.unread:
		return ProxyUnread
	case !p.static.docker:
		return ProxyIgnoresLabels
	case !set && !p.static.exposedByDefault:
		return EnableMissing
	}
	return ""
}

func (p *proxy) notRolledOut(i *instance) Code {
	if i.absent == "" && p.own && routes.AwaitsRollout(i.labels, i.networks) {
		return NotRolledOut
	}
	return i.absent
}

// services are the names of the services Traefik makes for the container.
func (i *instance) services() []string {
	if len(i.def.services) == 0 {
		return []string{i.defaultService()}
	}
	return sortedKeys(i.def.services)
}

// network judges whether the proxy reaches the address that Traefik picks. A router whose container it does not reach is
// there all the same.
func (p *proxy) network(i *instance, v *verdict) {
	named := i.labels[networkLabel]
	if named == "" {
		named = p.static.network
	}
	usable := i.networks
	if slices.Contains(i.networks, named) {
		usable = []string{named}
	}
	shared := 0
	for _, n := range usable {
		if slices.Contains(p.networks, n) {
			shared++
		}
	}
	switch {
	case p.hostNetwork, len(usable) == 0:
		v.doubt(maybe, reason(NetworkUnchecked))
	case shared == len(usable) && !slices.Contains(usable, "host") && !slices.Contains(usable, "none"):
	case shared > 0:
		v.doubt(yes, reason(NetworkAmbiguous))
	case p.own && i.stack != "":
		v.fail(yes, reason(NoNetwork, routes.NetworkName(i.stack)))
	default:
		v.fail(yes, reason(NoNetworkExisting, p.name))
	}
}

// candidate is one router with what is known about it.
type candidate struct {
	verdict
	// from is the container whose labels define it, nil for a router of a file.
	from *instance
	name string
	def  *router
	// service is the one of the container it leads to.
	service  string
	port     int
	rule     rule
	parsed   bool
	priority int
	// serves has the entry points it answers on, each with whether over TLS.
	serves map[string]bool
	status Status
}

func (c *candidate) owner() string {
	if c.from == nil {
		return strings.TrimPrefix(c.name, "qhost-")
	}
	return c.from.owner()
}

// judge finds what the labels of all containers and the files of the proxy lead to.
func (p *proxy) judge(instances []*instance, unread bool) (labels, files []*candidate) {
	for _, i := range instances {
		labels = append(labels, p.routers(i, instances)...)
	}
	conflicts(labels)
	for _, name := range sortedKeys(p.files.routers) {
		files = append(files, p.fileRouter(name))
	}
	more := p.moreRoutes || slices.ContainsFunc(labels, func(c *candidate) bool { return c.from.other != "" && c.loaded > no })
	for _, c := range labels {
		if c.loaded > no && unread {
			c.doubt(yes, reason(Unread))
		}
		if c.loaded > no && more && c.name != "" {
			c.doubt(yes, reason(OtherRoutes, p.name))
		}
	}
	for _, c := range labels {
		c.settle(p, slices.Concat(labels, files))
	}
	return labels, files
}

// routers judges each router of a container by itself; one without a name stands for labels that define none.
func (p *proxy) routers(i *instance, instances []*instance) []*candidate {
	v, done := p.admit(i)
	names := sortedKeys(i.def.routers)
	if len(names) == 0 {
		names = []string{""}
	}
	var out []*candidate
	for _, name := range names {
		c := &candidate{verdict: v.clone(), from: i, name: name, def: i.def.routers[name]}
		switch {
		case !done:
			p.router(c, instances)
		case p.unread:
			p.knownEntryPoints(c)
		}
		c.port = i.knownPort(c.def)
		out = append(out, c)
	}
	return out
}

// knownPort is the port Traefik takes for a router: the one the labels name, else the only one the container exposes.
func (i *instance) knownPort(def *router) int {
	services := i.services()
	name := ""
	switch {
	case def == nil:
		return 0
	case def.service != "":
		name, _, _ = strings.Cut(def.service, "@")
	case len(services) == 1:
		name = services[0]
	}
	if s := i.def.services[name]; s != nil && s.port != "" {
		n, err := strconv.Atoi(s.port)
		if err != nil || n < 1 || n > 65535 {
			return 0
		}
		return n
	}
	if name != "" && len(i.ports) == 1 {
		return i.ports[0]
	}
	return 0
}

// knownEntryPoints is all that can be said when only the names of the entry points are known.
func (p *proxy) knownEntryPoints(c *candidate) {
	if c.def == nil || len(p.entryNames) == 0 || len(c.def.entryPoints) == 0 ||
		slices.ContainsFunc(c.def.entryPoints, func(e string) bool { return slices.Contains(p.entryNames, e) }) {
		return
	}
	c.fail(no, reason(EntryPointUnknown, strings.Join(c.def.entryPoints, ", ")))
}

// conflicts finds names that two services use for a router or a service: Traefik keeps neither, or mixes their containers.
func conflicts(all []*candidate) {
	for _, a := range all {
		for _, b := range all {
			if a.from == b.from || a.loaded == no || b.loaded == no || a.owner() == b.owner() && sameLabels(a.from.labels, b.from.labels) {
				continue
			}
			_, shared := b.from.def.services[a.service]
			if !(a.name != "" && a.name == b.name) && !(shared && a.from.def.services[a.service] != nil) {
				continue
			}
			if r := reason(NameConflict, b.owner()); b.loaded == yes {
				a.fail(a.loaded, r)
			} else if b.loaded == maybe {
				a.doubt(maybe, r)
			}
		}
	}
}

func sameLabels(a, b map[string]string) bool {
	return !slices.ContainsFunc(sortedKeys(a), func(k string) bool { return strings.HasPrefix(k, "traefik.") && a[k] != b[k] }) &&
		!slices.ContainsFunc(sortedKeys(b), func(k string) bool { return strings.HasPrefix(k, "traefik.") && a[k] != b[k] })
}
