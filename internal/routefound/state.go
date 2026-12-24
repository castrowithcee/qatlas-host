package routefound

import (
	"fmt"
	"strings"
	"unicode"
)

// State says whether Traefik serves a router of the labels.
type State string

const (
	// StateActive means that Traefik sends the requests to the container. It does not say that the app answers.
	StateActive State = "active"
	// StateInactive means that Traefik does not, for the Reasons given.
	StateInactive State = "inactive"
	// StateUnknown means that qhost cannot tell, for the Reasons given.
	StateUnknown State = "unknown"
)

// Code names a Reason. The codes are stable: scripts read them, and the terminal interface has its texts by them.
type Code string

const (
	// Reasons why a router is not active.
	EnableMissing       Code = "enable-missing"
	Disabled            Code = "disabled"
	EnableValue         Code = "enable-value"
	LabelsOff           Code = "labels-off"
	ProxyIgnoresLabels  Code = "proxy-ignores-labels"
	CaddyProxy          Code = "caddy"
	ProxyDown           Code = "proxy-down"
	ProxyOutdated       Code = "proxy-outdated"
	Rootless            Code = "rootless"
	OtherEngine         Code = "other-engine"
	NotRolledOut        Code = "not-rolled-out"
	NotRunning          Code = "not-running"
	Unhealthy           Code = "unhealthy"
	LabelInvalid        Code = "label-invalid"
	NoNetwork           Code = "no-network"
	NoNetworkExisting   Code = "no-network-existing"
	PortMissing         Code = "port-missing"
	NoRule              Code = "no-rule"
	RuleInvalid         Code = "rule-invalid"
	EntryPointUnknown   Code = "entrypoint-unknown"
	EntryPointRedirects Code = "entrypoint-redirects"
	TLSMismatch         Code = "tls-mismatch"
	ResolverUnknown     Code = "resolver-unknown"
	ServiceUnknown      Code = "service-unknown"
	ServiceAmbiguous    Code = "service-ambiguous"
	MiddlewareUnknown   Code = "middleware-unknown"
	NameConflict        Code = "name-conflict"
	DomainDuplicate     Code = "domain-duplicate"
	RouteFirst          Code = "route-first"

	// Reasons why qhost cannot tell.
	NoProxy             Code = "no-proxy"
	Unread              Code = "containers-unread"
	ProxyUnread         Code = "proxy-unread"
	ProxyStale          Code = "proxy-stale"
	ProxyConstraints    Code = "proxy-constraints"
	OtherRoutes         Code = "other-routes"
	LabelUnchecked      Code = "label-unchecked"
	NetworkAmbiguous    Code = "network-ambiguous"
	NetworkUnchecked    Code = "network-unchecked"
	PortAmbiguous       Code = "port-ambiguous"
	RuleUnchecked       Code = "rule-unchecked"
	DefaultRule         Code = "default-rule"
	NoDomain            Code = "no-domain"
	ServiceUnchecked    Code = "service-unchecked"
	MiddlewareUnchecked Code = "middleware-unchecked"
	DomainShared        Code = "domain-shared"
	NotHTTP             Code = "not-http"

	// Hints, which leave the state as it is.
	NoCertificate    Code = "no-certificate"
	LabelsChanged    Code = "labels-changed"
	EntryPointPartly Code = "entrypoint-partly"
)

// texts are the English sentences, and the number of the arguments of each code is that of its places.
var texts = map[Code]string{
	EnableMissing:       "the label traefik.enable=true is missing",
	Disabled:            "the label traefik.enable turns the service off",
	EnableValue:         "the label traefik.enable is not exactly true",
	LabelsOff:           "Traefik does not read labels, because its setting stack-labels is off; turn it on with 'qhost software configure', or add a route",
	ProxyIgnoresLabels:  "the Traefik in container %s is not set up to read Docker labels",
	CaddyProxy:          "the reverse proxy is Caddy, which reads no Traefik labels; add a route instead",
	ProxyDown:           "the Traefik of qhost does not run; roll out its stack with 'qhost stack deploy traefik'",
	ProxyOutdated:       "Traefik was not rolled out since it reads labels; roll it out with 'qhost stack deploy traefik'",
	Rootless:            "it runs in the engine %s, which the Traefik of qhost does not read; add a route to a port on the host instead",
	OtherEngine:         "it runs in the container engine %s, and the Traefik in the engine %s does not read it",
	NotRolledOut:        "the stack was not rolled out since its labels count or were changed; roll it out with 'qhost stack deploy'",
	NotRunning:          "no container of the service runs",
	Unhealthy:           "the container is %s by its health check, and Traefik leaves it out until it is healthy",
	LabelInvalid:        "the label %s has a value that Traefik refuses, and with it all labels of the container",
	NoNetwork:           "the proxy and the container share no network; take traefik.docker.network and network_mode out of the compose file and roll the stack out, then qhost joins only the two with the network %s, or add a route",
	NoNetworkExisting:   "the proxy in container %s and this container share no network; they need one that only these two are in",
	PortMissing:         "the container exposes no port and the labels name none for service %s; set loadbalancer.server.port or expose the port",
	NoRule:              "the labels have no rule with a domain",
	RuleInvalid:         "the rule has a form that Traefik refuses",
	EntryPointUnknown:   "the proxy has no entry point %s",
	EntryPointRedirects: "the entry point %s only redirects to HTTPS; leave entrypoints out or name the one for HTTPS",
	TLSMismatch:         "the entry point %s and the tls label do not fit: HTTPS needs tls, plain HTTP must not have it",
	ResolverUnknown:     "the proxy has no certificate resolver %s, so browsers refuse its certificate",
	ServiceUnknown:      "no labels define the service %s that the router names",
	ServiceAmbiguous:    "the labels define several services and the router names none",
	MiddlewareUnknown:   "the middleware %s is not defined",
	NameConflict:        "%s uses the same name for a router or service, and Traefik drops or mixes both; give each its own name",
	DomainDuplicate:     "the domain %s is also in the labels of %s",
	RouteFirst:          "for the domain %s the route %s goes first, because the labels set a lower priority",

	NoProxy:             "qhost found no Traefik in a container on this host",
	Unread:              "the containers could not all be read",
	ProxyUnread:         "the configuration of the Traefik in container %s cannot be read",
	ProxyStale:          "the configuration of the Traefik in container %s was changed after it started and counts from its next start on",
	ProxyConstraints:    "the Traefik in container %s picks containers by a rule that qhost does not check",
	OtherRoutes:         "the Traefik in container %s has further routes that qhost cannot read, and one may take the domain",
	LabelUnchecked:      "qhost does not check the label %s",
	NetworkAmbiguous:    "the container is in several networks, Traefik picks any of them, and the proxy is not in each; name one in traefik.docker.network",
	NetworkUnchecked:    "qhost cannot tell whether the proxy reaches the container with their network settings",
	PortAmbiguous:       "the container exposes several ports, and Traefik takes the lowest, %s; set loadbalancer.server.port to the right one",
	RuleUnchecked:       "qhost cannot check this rule",
	DefaultRule:         "the labels have no rule, and the default rule of the proxy counts, which qhost does not check",
	NoDomain:            "the rule names no single domain",
	ServiceUnchecked:    "qhost does not check the service %s, which is defined elsewhere",
	MiddlewareUnchecked: "qhost does not check the middleware %s",
	DomainShared:        "another rule, in %s, may take the domain %s",
	NotHTTP:             "the labels are for TCP or UDP, which qhost does not check",

	NoCertificate:    "without a certificate resolver Traefik gets no certificate from Let's Encrypt for it",
	LabelsChanged:    "the compose file has other labels by now, which count from the next rollout on",
	EntryPointPartly: "the proxy has no entry point %s, and only the others count",
}

// Codes lists every code.
func Codes() []Code { return sortedKeys(texts) }

// Template is the English text of a code with a %s for each argument, for interfaces that translate it.
func Template(c Code) string { return texts[c] }

// Reason says why a router has its state, or a Hint what to know about it. Args are the names its text needs, in the
// order of its places. They come from labels, so they are masked and cut.
type Reason struct {
	Code Code
	Args []string
}

// Text is the reason as an English sentence without an end.
func (r Reason) Text() string {
	args := make([]any, len(r.Args))
	for i, a := range r.Args {
		args[i] = a
	}
	return fmt.Sprintf(texts[r.Code], args...)
}

func reason(code Code, args ...string) Reason {
	for i, a := range args {
		args[i] = clip(a)
	}
	return Reason{Code: code, Args: args}
}

const maxArgRunes = 100

// Clip masks what cannot be printed and cuts a text that comes from labels.
func Clip(s string) string { return clip(s) }

func clip(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
	if r := []rune(s); len(r) > maxArgRunes {
		return string(r[:maxArgRunes-1]) + "…"
	}
	return s
}

// Status is what qhost can say about one router of the labels.
type Status struct {
	// State is empty where the labels are not for Traefik. With several domains it is the best one of them.
	State   State
	Reasons []Reason
	Hints   []Reason
	// Domains has each domain of the rule with its own state.
	Domains []DomainStatus
	// Proxy is the container of the Traefik the status is about, empty when there is none; Own says it is the one of
	// qhost, where a route of qhost can replace the labels.
	Proxy string
	Own   bool
	// Port is the port of the container that Traefik sends to, zero where it is not known.
	Port int
}

// DomainStatus is the state of one domain of a router.
type DomainStatus struct {
	Domain  string
	State   State
	Reasons []Reason
}

// ReasonText joins the reasons and then the hints to one line.
func ReasonText(reasons ...Reason) string {
	out := make([]string, len(reasons))
	for i, r := range reasons {
		out[i] = r.Text()
	}
	return strings.Join(out, "; ")
}

// RouteState says what the labels do to a route of qhost.
type RouteState string

const (
	// RouteReplaced means that an active router of the labels serves the domain in place of the route.
	RouteReplaced RouteState = "replaced"
	// RouteBlocked means that a router of the labels takes the domain although it is not active.
	RouteBlocked RouteState = "blocked"
)

// RouteStatus is the state of a route of qhost, with the labels By that take its domain. It is empty for a route that
// no labels are known to touch, which does not say that the route works.
type RouteStatus struct {
	State RouteState
	By    Found
}

// Text is the state as an English sentence without an end, empty without one.
func (s RouteStatus) Text() string {
	switch s.State {
	case RouteReplaced:
		return "the labels of " + s.By.Owner() + " serve the domain; the route can be removed"
	case RouteBlocked:
		return "the labels of " + s.By.Owner() + " take the domain but do not work: " + ReasonText(s.By.Status.Reasons...)
	}
	return ""
}

// Owner names what carries the labels: stack/service, or the container.
func (f Found) Owner() string { return clip(ownerName(f.Stack, f.Service, f.Container)) }

func ownerName(stack, service, container string) string {
	switch {
	case stack == "":
		return container
	case service == "":
		return stack
	}
	return stack + "/" + service
}
