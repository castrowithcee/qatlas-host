package control

import (
	"net"
	"regexp"
)

// ControlRouteSetCommand changes the ways this control station takes to a coupled host, and ControlRouteClearCommand
// takes the way over qrelay away. Only this station uses them: nothing is sent to the host. Only root may send them.
// Their arguments are RouteSetArgs and RouteClearArgs, their answer is RouteResult.
const (
	ControlRouteSetCommand   = "control.route.set"
	ControlRouteClearCommand = "control.route.clear"
)

// Relay is the way to a host over qrelay: a service of a machine of a person, as qrelay names them.
type Relay struct {
	Service string `json:"service"`
	Person  string `json:"person"`
	Machine string `json:"machine"`
}

// RouteSetArgs names the host as HostEntry.Name and what changes: Relay sets the way over qrelay, Address and Port set
// the direct one, RelayOnly takes the direct one away. What is empty stays as it is.
type RouteSetArgs struct {
	Host      string `json:"host"`
	Relay     *Relay `json:"relay,omitempty"`
	RelayOnly bool   `json:"relay_only,omitempty"`
	Address   string `json:"address,omitempty"`
	Port      int    `json:"port,omitempty"`
}

// RouteClearArgs names the host as HostEntry.Name.
type RouteClearArgs struct {
	Host string `json:"host"`
}

// RouteResult is the name of the host after the change, which follows its ways, and the ways it has now.
type RouteResult struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Port    int    `json:"port,omitempty"`
	Relay   *Relay `json:"relay,omitempty"`
}

// The ways to a host, as HostEntry.Route names them.
const (
	RouteDirect = "direct"
	RouteRelay  = "relay"
)

// The codes of a refused route; an unknown host is CodeNotCoupled.
const (
	// CodeRouteInvalid: a name for qrelay, an address or a port is not valid.
	CodeRouteInvalid = "route-invalid"
	// CodeRouteLast: the host would have no way left.
	CodeRouteLast = "route-last"
	// CodeRouteTaken: another coupled host has this name already.
	CodeRouteTaken = "route-taken"
)

// The codes of a way over qrelay that did not come about, so nothing was sent. They are also the Reason of a HostEntry
// and of a RekeyHost. Where the host has a direct way, that one failed as well.
const (
	// CodeRelayMissing: there is no program qrelay on this host.
	CodeRelayMissing = "relay-missing"
	// CodeRelayDenied: the user of this control station may not use the client of qrelay or the service.
	CodeRelayDenied = "relay-denied"
	// CodeRelayNotFound: qrelay knows no such service, person or machine.
	CodeRelayNotFound = "relay-not-found"
	// CodeRelayUnreachable: no client of qrelay runs here, the machine is offline or the service does not answer. What
	// qrelay said tells which.
	CodeRelayUnreachable = "relay-unreachable"
)

var relayTexts = map[string]string{
	CodeRelayMissing:     "the program qrelay is not installed here",
	CodeRelayDenied:      "qrelay does not let this control station connect",
	CodeRelayNotFound:    "qrelay knows no such service",
	CodeRelayUnreachable: "the host is not reached over qrelay",
}

// RelayText says in plain words why the way over qrelay did not come about, empty for a code that is none of it. said
// is what qrelay said, cleaned; direct says that the host has a direct way, which failed as well.
func RelayText(code, said string, direct bool) string {
	text, ok := relayTexts[code]
	if !ok {
		return ""
	}
	if direct {
		text = "both ways failed: there is no direct connection, and " + text
	}
	if said != "" {
		text += ": " + said
	}
	return text
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

// ValidHostAddress reports whether a is an IP address or has the form of a host name.
func ValidHostAddress(a string) bool { return net.ParseIP(a) != nil || hostName.MatchString(a) }
