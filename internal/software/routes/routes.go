// Package routes is the neutral list of routes from a domain to an app, which qhost leads in the stack repository
// whatever the reverse proxy is, and the writer that turns it into the files of one proxy (Traefik). The list holds
// only validated values: they end up in the configuration of the proxy, so nothing else may reach it.
package routes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Target kinds.
const (
	// KindStack is a service of a stack that joins the network qhost makes between it and the proxy.
	KindStack = "stack"
	// KindHost is a service on the host itself, reached on the address of the gateway of that network.
	KindHost = "host"
)

// Certificate kinds.
const (
	// CertACME is a certificate that the proxy gets from an ACME server, Let's Encrypt by default.
	CertACME = "acme"
	// CertInternal is the certificate the proxy makes itself, for hosts without a public name and for tests.
	CertInternal = "internal"
)

// FormatVersion is the number of the format of the list file.
const FormatVersion = 1

// MaxRoutes bounds the list, so that a file cannot grow without limit.
const MaxRoutes = 5000

// Target is where a route leads.
type Target struct {
	Kind string `json:"kind"`
	// Stack and Service name the service of a KindStack target; both are empty for KindHost.
	Stack   string `json:"stack,omitempty"`
	Service string `json:"service,omitempty"`
	Port    int    `json:"port"`
}

// Route sends the requests for Domain to Target.
type Route struct {
	Domain string `json:"domain"`
	Target Target `json:"target"`
	Cert   string `json:"cert"`
}

// List is the content of the list file.
type List struct {
	Version int     `json:"version"`
	Routes  []Route `json:"routes"`
}

var (
	// label is one part of a domain: ASCII letters, digits and inner dashes. An IDN is given in its punycode form
	// (xn--...), which this accepts, so the file never holds a name that two programs could read differently.
	label       = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	allNumeric  = regexp.MustCompile(`^[0-9]+$`)
	stackName   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	serviceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)
)

// ValidDomain checks a domain and returns it in lower case. It needs at least two labels and an ASCII form. A
// wildcard is refused: the proxy gets certificates with the HTTP challenge, which cannot issue one. A name in
// Unicode is refused with the hint to give its punycode form, and an address is no domain.
func ValidDomain(domain string) (string, error) {
	d := strings.ToLower(domain)
	if d == "" || len(d) > 253 {
		return "", errors.New("a domain has 1 to 253 characters")
	}
	if strings.Contains(d, "*") {
		return "", errors.New("a wildcard domain is not supported: certificates come with the HTTP challenge, which cannot issue one; add each name")
	}
	for _, r := range d {
		if r > 0x7f {
			return "", errors.New("a domain is written in ASCII; give an international name in its punycode form (xn--...)")
		}
	}
	parts := strings.Split(d, ".")
	if len(parts) < 2 {
		return "", errors.New("a domain has at least two parts, for example app.example.org")
	}
	for _, p := range parts {
		if !label.MatchString(p) {
			return "", errors.New("each part of a domain has 1 to 63 letters, digits or dashes, and no dash at either end; no empty part, no trailing dot")
		}
	}
	if allNumeric.MatchString(parts[len(parts)-1]) {
		return "", errors.New("an IP address is not a domain")
	}
	return d, nil
}

// Check validates a route and returns it with the domain in lower case.
func (r Route) Check() (Route, error) {
	d, err := ValidDomain(r.Domain)
	if err != nil {
		return Route{}, err
	}
	r.Domain = d
	if r.Cert != CertACME && r.Cert != CertInternal {
		return Route{}, fmt.Errorf("the certificate is %q or %q", CertACME, CertInternal)
	}
	t := r.Target
	if t.Port < 1 || t.Port > 65535 {
		return Route{}, errors.New("the port is a number from 1 to 65535")
	}
	switch t.Kind {
	case KindStack:
		if !stackName.MatchString(t.Stack) {
			return Route{}, errors.New("the stack name has lower case letters, digits, dashes and underscores")
		}
		if !serviceName.MatchString(t.Service) {
			return Route{}, errors.New("the service name has letters, digits, dashes and underscores")
		}
	case KindHost:
		if t.Stack != "" || t.Service != "" {
			return Route{}, errors.New("a target on the host has a port only")
		}
	default:
		return Route{}, fmt.Errorf("the target is %q or %q", KindStack, KindHost)
	}
	return r, nil
}

// Check validates every route and refuses a domain that is there twice.
func (l List) Check() (List, error) {
	if len(l.Routes) > MaxRoutes {
		return List{}, fmt.Errorf("at most %d routes", MaxRoutes)
	}
	out := List{Version: FormatVersion, Routes: make([]Route, 0, len(l.Routes))}
	seen := map[string]bool{}
	for _, r := range l.Routes {
		c, err := r.Check()
		if err != nil {
			return List{}, fmt.Errorf("route %q: %w", r.Domain, err)
		}
		if seen[c.Domain] {
			return List{}, fmt.Errorf("the domain %s has two routes", c.Domain)
		}
		seen[c.Domain] = true
		out.Routes = append(out.Routes, c)
	}
	slices.SortFunc(out.Routes, func(a, b Route) int { return strings.Compare(a.Domain, b.Domain) })
	return out, nil
}

// With returns the list with route added; a route for the domain that is there already is an error.
func (l List) With(r Route) (List, error) {
	return List{Routes: append(slices.Clone(l.Routes), r)}.Check()
}

// Without returns the list without the route of domain; a domain that has none is an error.
func (l List) Without(domain string) (List, error) {
	d := strings.ToLower(domain)
	rest := slices.DeleteFunc(slices.Clone(l.Routes), func(r Route) bool { return r.Domain == d })
	if len(rest) == len(l.Routes) {
		return List{}, fmt.Errorf("there is no route for %s", domain)
	}
	return List{Routes: rest}.Check()
}

// Encode returns the file content of the list: sorted, indented JSON that ends with a newline.
func (l List) Encode() ([]byte, error) {
	c, err := l.Check()
	if err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	return append(b, '\n'), err
}

// Decode reads and validates a list file. Unknown fields and other format numbers are refused.
func Decode(data []byte) (List, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return List{Version: FormatVersion}, nil
	}
	var l List
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return List{}, fmt.Errorf("the list of routes cannot be read: %w", err)
	}
	if l.Version != FormatVersion {
		return List{}, fmt.Errorf("the list of routes has format %d; this qhost reads format %d", l.Version, FormatVersion)
	}
	return l.Check()
}
