package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/netip"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// routeSpec is the ufw route rule that forwards inside the network of the VPN.
func routeSpec(n netip.Prefix) []string {
	return []string{"route", "allow", "in", "on", vpnhub.Interface, "out", "on", vpnhub.Interface, "from", n.String(), "to", n.String()}
}

// internetSpec is the ufw route rule that forwards the traffic of the network from the interface to the outside.
func internetSpec(n netip.Prefix) []string {
	return []string{"route", "allow", "in", "on", vpnhub.Interface, "from", n.String()}
}

// routePart adds (add) or deletes what forwards inside the network of the VPN in the firewall that leads, or with internet
// what forwards the traffic of the devices to the outside. A firewall that is not firewalld is ufw, also the empty one of
// a state from before firewalld.
func (h VPNHost) routePart(leads string, n netip.Prefix, add, internet bool) Plan {
	if leads == fwFirewalld {
		return h.policyPart(n, add, internet)
	}
	return h.ufwRoutePart(n, add, internet)
}

// ufwRoutePart adds (add) or deletes a ufw route rule of the network with its comment: the one inside the network, or
// with internet the one to the outside. ufw deletes a route rule as "ufw route delete allow ...": "ufw delete route ..."
// is invalid syntax there.
func (h VPNHost) ufwRoutePart(n netip.Prefix, add, internet bool) Plan {
	spec, comment := routeSpec(n), vpnhub.RouteComment
	if internet {
		spec, comment = internetSpec(n), vpnhub.InternetRouteComment
	}
	argv := append([]string{"ufw"}, spec...)
	if add {
		argv = append(argv, "comment", comment)
	} else {
		argv = append([]string{"ufw", "route", "delete"}, spec[1:]...)
	}
	has := func() (bool, error) { return hasUFWRoute(h.Firewall.Env.FS, n, internet) }
	return Plan{
		Commands: []Command{{Argv: argv}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.Firewall.ufwLeads(ctx); err != nil {
				return nil, err
			}
			there, err := has()
			switch {
			case err != nil:
				return nil, Refusef("the rules of the firewall cannot be read: %v", err)
			case add && there:
				return nil, Refusef(vpnRouteBlocked, n, vpnhub.Interface)
			case !add && !there:
				return json.RawMessage(noFileState), nil // nothing to delete, as after a rule taken away by hand
			}
			return json.Marshal(vpnRouteState{Network: n.String(), Add: add})
		},
		Check: func(context.Context) error {
			if there, err := has(); err != nil || there != add {
				return fmt.Errorf("the forwarding rule of ufw for %s is not as wanted after the change", n)
			}
			return nil
		},
	}
}

// vpnRouteState is a route rule that a part added (Add) or deleted. Firewall is fwFirewalld for rules in its policy; empty
// is ufw.
type vpnRouteState struct {
	Network  string `json:"network"`
	Add      bool   `json:"add,omitempty"`
	Firewall string `json:"firewall,omitempty"`
}

// hasUFWRoute reads user.rules for the route rule that ufwRoutePart makes, e.g.
//
//	### tuple ### route:allow any any 10.99.0.0/24 any 10.99.0.0/24 in_qhost0!out_qhost0
//	### tuple ### route:allow any any 0.0.0.0/0 any 10.99.0.0/24 in_qhost0
func hasUFWRoute(fsys fs.FS, n netip.Prefix, internet bool) (bool, error) {
	data, err := fs.ReadFile(fsys, "etc/ufw/user.rules")
	if err != nil {
		return false, err
	}
	dst, dir := n.String(), "in_"+vpnhub.Interface+"!out_"+vpnhub.Interface
	if internet {
		dst, dir = "0.0.0.0/0", "in_"+vpnhub.Interface
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) >= 10 && strings.Join(f[:3], " ") == "### tuple ###" && f[3] == "route:allow" && f[6] == dst && f[8] == n.String() && f[9] == dir {
			return true, nil
		}
	}
	return false, nil
}
