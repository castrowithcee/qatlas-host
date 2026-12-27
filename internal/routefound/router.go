package routefound

import (
	"slices"
	"strconv"
	"strings"
)

// router judges one router of the labels of a container that Traefik reads.
func (p *proxy) router(c *candidate, instances []*instance) {
	i := c.from
	if c.def == nil {
		c.def = &router{}
		if i.other != "" {
			c.doubt(maybe, reason(NotHTTP))
			return
		}
	}
	for _, k := range c.def.unchecked {
		c.doubt(maybe, reason(LabelUnchecked, k))
	}
	p.service(c, instances)
	p.readRule(c)
	p.entryPoints(c)
	for _, m := range c.def.middlewares {
		p.middleware(c, m, instances)
	}
}

// service finds the service of the router and the port Traefik takes for it.
func (p *proxy) service(c *candidate, instances []*instance) {
	i, own := c.from, c.from.services()
	name, provider, _ := strings.Cut(c.def.service, "@")
	switch {
	case c.def.service == "" && len(own) > 1:
		c.fail(no, reason(ServiceAmbiguous))
		return
	case c.def.service == "":
		name = own[0]
	case provider != "" && provider != "docker":
		c.doubt(maybe, reason(ServiceUnchecked, c.def.service))
		return
	case !slices.Contains(own, name):
		if slices.ContainsFunc(instances, func(o *instance) bool { return slices.Contains(o.services(), name) }) {
			c.doubt(maybe, reason(ServiceUnchecked, name))
		} else {
			c.fail(no, reason(ServiceUnknown, name))
		}
		return
	}
	c.service = name
	if s := i.def.services[name]; (s == nil || s.port == "") && len(i.ports) > 1 {
		c.doubt(yes, reason(PortAmbiguous, strconv.Itoa(i.ports[0])))
	}
}

func (p *proxy) readRule(c *candidate) {
	text := c.def.rule
	switch {
	case text == "" && p.static.defaultRule:
		c.doubt(maybe, reason(DefaultRule))
		return
	case text == "":
		c.fail(no, reason(NoRule))
		return
	}
	newest := p.newest && !p.static.oldRules && slices.Contains([]string{"", "v3", "default"}, strings.ToLower(c.def.ruleSyntax))
	c.rule, c.parsed = parseRule(text, newest)
	switch {
	case opaque(text), !newest && !(c.parsed && c.rule.simple()), c.parsed && !p.own && strings.Contains(text, "*."):
		c.doubt(maybe, reason(RuleUnchecked))
	case !c.parsed:
		c.fail(no, reason(RuleInvalid))
	case len(c.rule.hosts()) == 0:
		c.doubt(yes, reason(NoDomain))
	}
	c.priority = c.def.priority
	if c.priority == 0 && c.parsed {
		c.priority = c.rule.priority(text)
	}
}

// entryPoints finds where the router answers. An entry point that only redirects sends every request away first.
func (p *proxy) entryPoints(c *candidate) {
	names := c.def.entryPoints
	if len(names) == 0 {
		names = p.static.defaults()
	}
	c.serves = map[string]bool{}
	wrong := map[Code][]string{}
	for _, name := range names {
		if code := p.entryPoint(c, name); code != "" {
			wrong[code] = append(wrong[code], name)
		}
	}
	if unknown := wrong[EntryPointUnknown]; len(c.serves) > 0 {
		if len(unknown) > 0 {
			add(&c.hints, reason(EntryPointPartly, strings.Join(unknown, ", ")))
		}
		return
	}
	for _, code := range []Code{TLSMismatch, EntryPointRedirects} {
		if len(wrong[code]) > 0 {
			c.fail(no, reason(code, strings.Join(wrong[code], ", ")))
			return
		}
	}
	c.fail(no, reason(EntryPointUnknown, strings.Join(wrong[EntryPointUnknown], ", ")))
}

// entryPoint adds one entry point to those that serve the router, or says why it does not.
func (p *proxy) entryPoint(c *candidate, name string) Code {
	e := p.static.entryPoints[name]
	if e == nil || e.udp {
		return EntryPointUnknown
	}
	if e.redirects && !e.unclear {
		return EntryPointRedirects
	}
	tls := c.def.tls
	if tls == nil {
		tls = e.tls
	}
	if e.port == 443 && tls == nil || e.port == 80 && tls != nil {
		return TLSMismatch
	}
	c.serves[name] = tls != nil
	p.entryPointSettings(c, e)
	p.certificate(c, tls)
	return ""
}

func (p *proxy) entryPointSettings(c *candidate, e *entryPoint) {
	refused := func(m string) bool {
		name, provider, _ := strings.Cut(m, "@")
		return provider != "file" || !acceptedMiddleware(p.files.middlewares[name])
	}
	if e.unclear || e.port == 0 || slices.ContainsFunc(e.middlewares, refused) {
		c.doubt(maybe, reason(ProxyUnread, p.name))
	}
}

func (p *proxy) certificate(c *candidate, tls *routerTLS) {
	switch {
	case tls == nil:
	case tls.options != "" && tls.options != "default":
		c.doubt(maybe, reason(LabelUnchecked, "tls.options"))
	case tls.resolver == "":
		add(&c.hints, reason(NoCertificate))
	case !slices.Contains(p.static.resolvers, tls.resolver):
		c.fail(yes, reason(ResolverUnknown, tls.resolver))
	}
}

// middleware judges a middleware the router names: Traefik does not serve a router with one it lacks or refuses.
func (p *proxy) middleware(c *candidate, ref string, instances []*instance) {
	name, provider, _ := strings.Cut(ref, "@")
	var found [][]entry
	switch provider {
	case "", "docker":
		for _, i := range instances {
			if m, ok := i.def.middlewares[name]; ok && (i == c.from || p.shows(i)) {
				found = append(found, m)
			}
		}
	case "file":
		if m, ok := p.files.middlewares[name]; ok {
			found = append(found, m)
		} else if p.moreRoutes {
			c.doubt(maybe, reason(MiddlewareUnchecked, ref))
			return
		}
	default:
		c.doubt(maybe, reason(MiddlewareUnchecked, ref))
		return
	}
	if len(found) == 0 {
		c.fail(no, reason(MiddlewareUnknown, ref))
	} else if slices.ContainsFunc(found, func(m []entry) bool { return !acceptedMiddleware(m) || !sameEntries(m, found[0]) }) {
		c.doubt(maybe, reason(MiddlewareUnchecked, ref))
	}
}

// shows says that Traefik may have the labels of the container.
func (p *proxy) shows(i *instance) bool {
	v, _ := p.admit(i)
	return v.loaded > no
}

func sameEntries(a, b []entry) bool {
	return slices.EqualFunc(a, b, func(x, y entry) bool { return x.value == y.value && x.key(0) == y.key(0) })
}

// fileRouter is a router of a file. qhost knows its own ones to work the way it wrote them.
func (p *proxy) fileRouter(name string) *candidate {
	c := &candidate{verdict: verdict{loaded: yes}, name: name, def: p.files.routers[name]}
	p.readRule(c)
	p.entryPoints(c)
	if !p.own || !strings.HasPrefix(name, "qhost-") || len(c.def.unchecked)+len(c.def.middlewares) > 0 {
		c.loaded = min(c.loaded, maybe)
	}
	return c
}
