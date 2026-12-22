package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The hub forwards and translates (NAT) the internet traffic of its devices only while at least one device has Internet:
// the first such device turns it on, the last one taken away turns it off, and the removal of the hub leaves nothing (see
// vpnhub.SetNAT). Three parts do it: the ufw route rule to the outside, the PostUp and PreDown lines in the configuration
// of the hub, which keep the NAT rule over every start, and the NAT rule on the running interface at once. Under firewalld
// the forwarding and the NAT are both rules of the policy of the hub, so the first part does it alone (vpn_firewalld.go).
const (
	vpnPartInternetRoute = "vpn-internet-route"
	vpnPartNATConfig     = "vpn-nat-config"
	vpnPartNATLive       = "vpn-nat-live"
)

// vpnNATState is the NAT of the network as a part turned it on or off; the undo does the opposite.
type vpnNATState struct {
	Network string `json:"network"`
	On      bool   `json:"on"`
}

// egressParts turn the internet traffic of the devices on, or off in the reverse order.
func (h VPNHost) egressParts(n netip.Prefix, on bool) []recipePart {
	leads := h.Firewall.leading()
	if leads == fwFirewalld {
		return []recipePart{{vpnPartInternetRoute, h.routePart(leads, n, on, true)}}
	}
	parts := []recipePart{{vpnPartInternetRoute, h.routePart(leads, n, on, true)}, {vpnPartNATConfig, natConfigPart(n, on)}, {vpnPartNATLive, natLivePart(n, on)}}
	if !on {
		parts[0], parts[2] = parts[2], parts[0]
	}
	return parts
}

// egressSentence tells what turning the internet traffic on or off does on the hub.
func (h VPNHost) egressSentence(n netip.Prefix, on bool) string {
	if h.Firewall.leading() == fwFirewalld {
		return firewalldEgressSentence(n, on)
	}
	if !on {
		return fmt.Sprintf(" It is the last device that uses the internet through the hub, so qhost also stops forwarding and translating "+
			"that traffic: it deletes the NAT rule (%s) on the running interface, its PostUp and PreDown lines in %s and the ufw route rule "+
			"from %s to the outside for %s.", strings.Join(vpnhub.NATArgv(n, "-D"), " "), vpnhub.ConfigPath, vpnhub.Interface, n)
	}
	return fmt.Sprintf(" It is the first device that uses the internet through the hub, so the hub now forwards and translates the internet "+
		"traffic of such devices (NAT, the devices appear on the internet with the address of the hub): qhost adds a ufw route rule from %s "+
		"to the outside for the network %s with the comment %q (the before.rules of ufw stay as they are), the NAT rule %s at once, and "+
		"PostUp and PreDown lines in %s that add and delete it with every start and stop of the interface. It all goes again with the last "+
		"such device.", vpnhub.Interface, n, vpnhub.InternetRouteComment, strings.Join(vpnhub.NATArgv(n, "-A"), " "), vpnhub.ConfigPath)
}

func natConfigPart(n netip.Prefix, on bool) Plan {
	verb := "off"
	if on {
		verb = "on"
	}
	return Plan{
		Commands: []Command{{Argv: []string{stepVPNDevice, "nat", verb, n.String()}, Builtin: true}},
		Capture: func(context.Context) (json.RawMessage, error) {
			return json.Marshal(vpnNATState{Network: n.String(), On: on})
		},
		Check: func(context.Context) error {
			cur, err := captureFile(vpnPath(vpnhub.ConfigPath))
			if err != nil || vpnhub.HasNAT(cur.Content, n) != on {
				return fmt.Errorf("the NAT lines in %s are not as wanted after the change", vpnhub.ConfigPath)
			}
			return nil
		},
	}
}

func natLivePart(n netip.Prefix, on bool) Plan {
	verb := "-D"
	if on {
		verb = "-A"
	}
	return Plan{
		Commands: []Command{{Argv: vpnhub.NATArgv(n, verb)}},
		Capture: func(context.Context) (json.RawMessage, error) {
			return json.Marshal(vpnNATState{Network: n.String(), On: on})
		},
	}
}

// inverseDevicePart does the opposite of what the recorded part of a device did; a route part that found nothing to
// delete did nothing.
func (h VPNHost) inverseDevicePart(ps recipePartState) (Plan, error) {
	if ps.Kind == vpnPartDevicePeer {
		return inverseDevicePeer(ps)
	}
	if ps.Kind == vpnPartInternetRoute {
		if len(ps.State) == 0 || string(ps.State) == noFileState {
			return Plan{}, nil
		}
		var st vpnRouteState
		n, err := decodeVPNNetwork(ps.State, &st)
		if err != nil {
			return Plan{}, err
		}
		return h.routePart(st.Firewall, n, !st.Add, true), nil
	}
	var st vpnNATState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	n, err := vpnhub.CheckNetwork(st.Network)
	if err != nil {
		return Plan{}, errors.New("the recorded network of the NAT is not usable")
	}
	if ps.Kind == vpnPartNATConfig {
		return natConfigPart(n, !st.On), nil
	}
	return natLivePart(n, !st.On), nil
}

// withoutEgress adds to the parts of the removal of a hub what goes while a device uses the internet through it: the ufw
// route rule goes, the NAT rule goes when the interface stops (PreDown), and its lines go with the configuration.
func (h VPNHost) withoutEgress(leads string, st vpnhub.State, n netip.Prefix, parts []recipePart) ([]recipePart, string) {
	if st.InternetDevices() == 0 {
		return parts, ""
	}
	egress := recipePart{vpnPartInternetRoute, h.routePart(leads, n, false, true)}
	if leads == fwFirewalld {
		// Its rules are in the policy, so they go before it and come back after it.
		return slices.Insert(parts, 1, egress), " Devices use the internet through the hub, so the rules of the policy for their internet traffic (forwarding and NAT) go too."
	}
	return slices.Insert(parts, 2, egress),
		fmt.Sprintf(" Devices use the internet through the hub, so qhost also deletes the ufw route rule from %s to the outside for %s; "+
			"the NAT rule goes when the interface stops.", vpnhub.Interface, n)
}
