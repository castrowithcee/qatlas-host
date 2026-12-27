package routefound

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// definition is what labels or a file of routes define.
type definition struct {
	routers  map[string]*router
	services map[string]*backend
	// middlewares have the entries below the name of each.
	middlewares map[string][]entry
	// invalid are the keys whose value Traefik refuses, unchecked those that qhost does not know.
	invalid, unchecked []string
}

type router struct {
	rule, service string
	ruleSyntax    string
	entryPoints   []string
	middlewares   []string
	priority      int
	tls           *routerTLS
	unchecked     []string
}

type routerTLS struct{ resolver, options string }

// backend is a service with the port its labels name, empty for none.
type backend struct{ port string }

// opaque says that a value is not the one Traefik reads: a secret or a control character in it was masked.
func opaque(value string) bool {
	return strings.Contains(value, redact.Marker) || strings.ContainsRune(value, unicode.ReplacementChar)
}

// define reads the entries of the section http.
func define(entries []entry, file bool) definition {
	d := definition{routers: map[string]*router{}, services: map[string]*backend{}, middlewares: map[string][]entry{}}
	for _, e := range entries {
		if len(e.path) < 2 {
			d.unchecked = append(d.unchecked, e.key(0))
			continue
		}
		name := e.path[1]
		switch strings.ToLower(e.path[0]) {
		case "routers":
			if d.routers[name] == nil {
				d.routers[name] = &router{}
			}
			d.router(d.routers[name], e)
		case "services":
			if d.services[name] == nil {
				d.services[name] = &backend{}
			}
			if !file {
				d.service(d.services[name], e)
			}
		case "middlewares":
			d.middlewares[name] = append(d.middlewares[name], entry{e.path[2:], e.value})
		default:
			d.unchecked = append(d.unchecked, e.key(0))
		}
	}
	for name, r := range d.routers {
		// The label tls=false turns everything below it off.
		if v, ok := valueOf(entries, "routers", name, "tls"); ok && v != "" && !strings.EqualFold(v, "true") {
			r.tls = nil
		}
	}
	return d
}

func valueOf(entries []entry, section, name, key string) (string, bool) {
	i := slices.IndexFunc(entries, func(e entry) bool {
		return len(e.path) == 3 && strings.EqualFold(e.path[0], section) && e.path[1] == name && strings.EqualFold(e.path[2], key)
	})
	if i < 0 {
		return "", false
	}
	return entries[i].value, true
}

var tlsDomain = regexp.MustCompile(`^tls\.domains\.\[\d+\](\.(main|sans))?$`)

func (d *definition) router(r *router, e entry) {
	key := e.key(2)
	switch {
	case opaque(e.value) && key != "rule":
		r.unchecked = append(r.unchecked, e.key(0))
		return
	case key == "tls" || strings.HasPrefix(key, "tls."):
		d.routerTLS(r, e)
		return
	}
	switch key {
	case "rule":
		r.rule = e.value
	case "service":
		r.service = e.value
	case "rulesyntax":
		r.ruleSyntax = strings.TrimSpace(e.value)
	case "entrypoints":
		r.entryPoints = list(e.value)
	case "middlewares":
		r.middlewares = list(e.value)
	case "priority":
		n, err := strconv.Atoi(e.value)
		if err != nil || n > math.MaxInt-1000 {
			d.invalid = append(d.invalid, e.key(0))
		}
		r.priority = n
	case "observability.accesslogs", "observability.metrics", "observability.tracing":
		if !isBool(e.value) {
			d.invalid = append(d.invalid, e.key(0))
		}
	default:
		r.unchecked = append(r.unchecked, e.key(0))
	}
}

func (d *definition) routerTLS(r *router, e entry) {
	if r.tls == nil {
		r.tls = &routerTLS{}
	}
	switch key := e.key(2); {
	case key == "tls", tlsDomain.MatchString(key):
	case key == "tls.certresolver":
		r.tls.resolver = e.value
	case key == "tls.options":
		r.tls.options = e.value
	default:
		r.unchecked = append(r.unchecked, e.key(0))
	}
}

func (d *definition) service(s *backend, e entry) {
	switch key := e.key(2); key {
	case "loadbalancer.server.port":
		s.port = e.value
		if n, err := strconv.Atoi(e.value); err != nil || n < 1 || n > 65535 {
			d.unchecked = append(d.unchecked, e.key(0))
		}
	case "loadbalancer.server.scheme":
		if !slices.Contains([]string{"http", "https", "h2c"}, e.value) {
			d.unchecked = append(d.unchecked, e.key(0))
		}
	case "loadbalancer.passhostheader", "loadbalancer.sticky.cookie.secure", "loadbalancer.sticky.cookie.httponly":
		if _, err := strconv.ParseBool(e.value); err != nil {
			d.invalid = append(d.invalid, e.key(0))
		}
	case "loadbalancer.sticky", "loadbalancer.sticky.cookie", "loadbalancer.sticky.cookie.name":
	default:
		d.unchecked = append(d.unchecked, e.key(0))
	}
}

// list splits a value at its commas; an empty one is no entry.
func list(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}
