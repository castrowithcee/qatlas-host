package routefound

import (
	"slices"
	"strings"
)

// probe stands for any path or name that no rule names.
const probe = "qhost-probe"

// settle turns the verdict into the status, and asks for each domain whether another router takes it.
func (c *candidate) settle(p *proxy, all []*candidate) {
	c.status = Status{Proxy: p.name, Own: p.own, Port: c.port, Hints: c.hints}
	state, reasons := StateActive, []Reason(nil)
	switch {
	case len(c.inactive) > 0:
		state, reasons = StateInactive, c.inactive
	case len(c.unknown) > 0:
		state, reasons = StateUnknown, c.unknown
	}
	c.status.State, c.status.Reasons = state, reasons
	if !c.parsed {
		return
	}
	for _, d := range c.rule.hosts() {
		s := DomainStatus{Domain: clip(d), State: state, Reasons: reasons}
		if state != StateInactive {
			if won, by := c.wins(d, p, all); won != yes {
				s = c.beaten(s, won, by)
			}
		}
		c.status.Domains = append(c.status.Domains, s)
	}
	if len(c.status.Domains) > 0 {
		c.status.State, c.status.Reasons = best(c.status.Domains)
	}
}

func (c *candidate) beaten(s DomainStatus, won answer, by *candidate) DomainStatus {
	switch {
	case by == c:
		return DomainStatus{s.Domain, StateUnknown, append(slices.Clone(c.unknown), reason(NoDomain))}
	case won == maybe:
		return DomainStatus{s.Domain, StateUnknown, append(slices.Clone(c.unknown), reason(DomainShared, by.owner(), s.Domain))}
	case by.from == nil:
		return DomainStatus{s.Domain, StateInactive, []Reason{reason(RouteFirst, s.Domain, by.owner())}}
	}
	return DomainStatus{s.Domain, StateInactive, []Reason{reason(DomainDuplicate, s.Domain, by.owner())}}
}

var stateRank = map[State]int{StateInactive: 1, StateUnknown: 2, StateActive: 3}

// best is the best state of the domains, with the reasons of those that are not active.
func best(domains []DomainStatus) (State, []Reason) {
	state, reasons := StateInactive, []Reason(nil)
	for _, d := range domains {
		if stateRank[d.State] > stateRank[state] {
			state = d.State
		}
		for _, r := range d.Reasons {
			add(&reasons, r)
		}
	}
	return state, reasons
}

// wins answers whether the router gets requests for the domain, and names the router that takes them otherwise.
func (c *candidate) wins(domain string, p *proxy, all []*candidate) (answer, *candidate) {
	host := domain
	if i := strings.LastIndex(domain, "*"); i >= 0 {
		host = probe + domain[i+1:]
	}
	paths := []string{"/" + probe}
	for _, path := range c.rule.paths() {
		paths = append(paths, path, strings.TrimSuffix(path, "/")+"/"+probe)
	}
	result, by := no, (*candidate)(nil)
	for _, path := range paths {
		if c.rule.match(host, path) == no {
			continue
		}
		won, other := c.winsAt(host, path, p, all)
		if by == nil || won > result {
			result, by = won, other
		}
		if result == yes {
			return yes, nil
		}
	}
	if by == nil {
		return maybe, c
	}
	return result, by
}

// winsAt asks for one request, on the entry point where the router stands best.
func (c *candidate) winsAt(host, path string, p *proxy, all []*candidate) (answer, *candidate) {
	result, by := no, (*candidate)(nil)
	for _, entry := range sortedKeys(c.serves) {
		won, other := yes, (*candidate)(nil)
		for _, o := range all {
			match := c.meets(o, entry, host, path)
			if match == no {
				continue
			}
			if this := c.against(o, match, p); this < won || this == won && this == no && o.priority > other.priority {
				won, other = this, o
			}
		}
		if by == nil || won > result {
			result, by = won, other
		}
		if result == yes {
			return yes, nil
		}
	}
	return result, by
}

// meets answers whether the other router matches the same request on the entry point and leads somewhere else.
func (c *candidate) meets(o *candidate, entry, host, path string) answer {
	tls, there := o.serves[entry]
	switch {
	case !there || tls != c.serves[entry] || o.loaded == no || c.sameTarget(o):
		return no
	case !o.parsed:
		return maybe
	}
	return o.rule.match(host, path)
}

// sameTarget says that both routers lead to the same service of the same container, or are one router.
func (c *candidate) sameTarget(o *candidate) bool {
	if c.from == nil || o.from == nil {
		return c == o
	}
	return c == o || c.owner() == o.owner() && (c.name == o.name || c.service == o.service && c.service != "")
}

// against compares the router with another one that matches the same request.
func (c *candidate) against(o *candidate, match answer, p *proxy) answer {
	if !o.parsed && o.def.priority == 0 {
		return maybe
	}
	known := match == yes && o.loaded == yes
	switch {
	case c.priority > o.priority:
		return yes
	case c.priority == o.priority && (c.from == nil) != (o.from == nil):
		// With equal priorities the provider for Docker goes before the one for files in the version of qhost.
		if !p.own {
			return maybe
		}
		if c.from != nil {
			return yes
		}
	}
	if known {
		return no
	}
	return maybe
}

// newRoute stands for a route of qhost as it writes one beside labels.
func (p *proxy) newRoute(domain string) *candidate {
	text := "Host(`" + domain + "`)"
	c := &candidate{verdict: verdict{loaded: yes}, name: "qhost-" + domain, def: &router{rule: text, priority: len(text) - 1, entryPoints: []string{"websecure"}, tls: &routerTLS{}}}
	p.readRule(c)
	p.entryPoints(c)
	return c
}

// routeStatus is what the labels do to a route of qhost for the domain.
func routeStatus(route *candidate, domain string, p *proxy, labels []*candidate) RouteStatus {
	won, by := route.wins(domain, p, labels)
	if won != no || by == nil || by.from == nil {
		return RouteStatus{}
	}
	out := RouteStatus{By: Found{Stack: by.from.stack, Service: by.from.service, Container: by.from.container,
		Router: by.name, Rule: by.def.rule, Status: by.status}}
	for _, d := range by.status.Domains {
		switch {
		case !hostMatches(d.Domain, domain):
		case d.State == StateActive:
			out.State = RouteReplaced
			return out
		case d.State == StateInactive:
			out.State = RouteBlocked
		}
	}
	if out.State == "" {
		return RouteStatus{}
	}
	return out
}
