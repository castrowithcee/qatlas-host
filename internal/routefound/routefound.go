// Package routefound finds the Traefik and Caddy labels that stacks and containers already carry, and Caddy containers
// that qhost did not set up, so that qhost can show them next to its own routes. It only reads: labels and
// configuration are never replaced, rewritten or removed.
package routefound

import (
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// maxContainers bounds how many running containers one search reads, one call each.
const maxContainers = 10000

// Found is one router that labels describe. Router and Rule are empty for a service that only sets traefik.enable.
type Found struct {
	// Stack is the stack (Compose project) the labels belong to; Service is its service. Container is the name of the
	// running container, empty when only a compose file has them. Engine is the container engine.
	Stack, Service, Container, Engine string
	Router, Rule                      string
	// Proxy names the proxy the labels or the container belong to: ProxyCaddy, or empty for Traefik.
	Proxy string
	// Enable is the value of traefik.enable as written, empty when the labels do not set it.
	Enable string
	// InCompose and Running say where the labels were read: in a compose file of a stack, in a running container.
	InCompose, Running bool
	// Status says what the Traefik of this host makes of the labels.
	Status Status
}

var ruleLabel = regexp.MustCompile(`^traefik\.http\.routers\.([^.]+)\.rule$`)

// Parse turns the labels of one service into its routers, sorted by name. Labels that are not about Traefik give none.
func Parse(labels map[string]string) []Found {
	enable, has := labels["traefik.enable"]
	var out []Found
	for k, v := range labels {
		if m := ruleLabel.FindStringSubmatch(k); m != nil {
			out = append(out, Found{Router: m[1], Rule: v, Enable: enable})
		}
	}
	if len(out) == 0 && has {
		out = append(out, Found{Enable: enable})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Router < out[j].Router })
	return out
}

// Source is what the search reads, over the service channel: the stacks of every deploy service, the containers of
// the host and one container in detail.
type Source interface {
	Stacks(ctx context.Context) ([]control.StacksResult, error)
	Containers(ctx context.Context) ([]control.ContainerGroup, error)
	Container(ctx context.Context, name string) (control.ContainerDetail, error)
}

// Result is what a search found, and what it could not read.
type Result struct {
	Found []Found
	Notes []string
	// proxies hold what the routes of qhost are up against.
	proxies []judged
}

type judged struct {
	*proxy
	labels, files []*candidate
}

// Route says what the labels do to the route of qhost for the domain.
func (r Result) Route(domain string) RouteStatus {
	for _, j := range r.proxies {
		i := slices.IndexFunc(j.files, func(c *candidate) bool { return c.name == "qhost-"+domain && c.loaded == yes })
		if j.own && i >= 0 {
			return routeStatus(j.files[i], domain, j.proxy, j.labels)
		}
	}
	return RouteStatus{}
}

// NewRoute says what the labels would do to a route of qhost for the domain that is not there yet.
func (r Result) NewRoute(domain string) RouteStatus {
	for _, j := range r.proxies {
		if j.own {
			return routeStatus(j.newRoute(domain), domain, j.proxy, j.labels)
		}
	}
	return RouteStatus{}
}

// Serving are the labels of an active router at the Traefik of qhost for exactly the domain.
func (r Result) Serving(domain string) (Found, bool) {
	for _, f := range r.Found {
		if f.Status.Own && slices.ContainsFunc(f.Status.Domains, func(d DomainStatus) bool { return d.Domain == domain && d.State == StateActive }) {
			return f, true
		}
	}
	return Found{}, false
}

// passing are the reasons that go away without a change of the labels.
var passing = []Code{NotRunning, NotRolledOut, Unhealthy, ProxyDown, ProxyOutdated}

// OnlyInLabels are the domains without a route in the list that labels at the Traefik of qhost lead to. active work now,
// open may work now or do so once their stack or the proxy runs again. With Caddy none of them works.
func (r Result) OnlyInLabels(list []routes.Route) (active, open []string) {
	for _, f := range r.Found {
		for _, d := range f.Status.Domains {
			if !f.Status.Own || slices.ContainsFunc(list, func(o routes.Route) bool { return o.Domain == d.Domain }) {
				continue
			}
			switch {
			case d.State == StateActive:
				active = append(active, d.Domain)
			case d.State == StateUnknown, len(d.Reasons) > 0 && slices.Contains(passing, d.Reasons[0].Code):
				open = append(open, d.Domain)
			}
		}
	}
	slices.Sort(active)
	slices.Sort(open)
	active = slices.Compact(active)
	return active, slices.DeleteFunc(slices.Compact(open), func(d string) bool { return slices.Contains(active, d) })
}

// Collect reads the labels of the running containers and the compose files of the stacks, and judges those for Traefik.
// A part that cannot be read is a note; the others are still shown.
func Collect(ctx context.Context, src Source) Result {
	c := collector{unread: map[string]bool{}}
	c.containers(ctx, src)
	c.stacks(ctx, src)
	c.judge()
	slices.SortStableFunc(c.found, func(a, b *Found) int {
		return cmp.Or(strings.Compare(a.Stack, b.Stack), strings.Compare(a.Service, b.Service), strings.Compare(a.Router, b.Router), strings.Compare(a.Rule, b.Rule))
	})
	for _, f := range c.found {
		c.res.Found = append(c.res.Found, *f)
	}
	return c.res
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) }
