package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// What the actions of the hub ask and say depending on the firewall that leads: its port, a takeover next to rules for the
// old interface, and the sentences of the plans.

// policyForwarding says in a plan what the policy of the hub does.
func policyForwarding(network string) string {
	return fmt.Sprintf("the policy %s to firewalld, which forwards traffic only inside the network %s and rejects everything else that the network "+
		"sends through this host (firewalld reloads for it: open connections stay, what was changed in the running firewall only is made again, "+
		"Docker writes its rules again, and no other policy changes; firewalld 2 or later also gets the interface %s into its default zone, "+
		"with the policy %s that keeps the other interfaces of the zone out of the VPN; where Docker makes iptables drop forwarded traffic, a direct "+
		"rule of firewalld lets the same traffic pass there)", vpnPolicy, network, vpnhub.Interface, vpnGuardPolicy)
}

func (h VPNHost) setupForwarding(n netip.Prefix) string {
	if h.Firewall.leading() == fwFirewalld {
		return policyForwarding(n.String())
	}
	return fmt.Sprintf("one ufw rule that forwards traffic only inside the network %s "+
		"(ufw keeps it; the forwarding policy of ufw and its before.rules and after.rules stay as they are)", n)
}

func (h VPNHost) moveForwarding(n netip.Prefix) string {
	if h.Firewall.leading() == fwFirewalld {
		return policyForwarding(n.String())
	}
	return fmt.Sprintf("one ufw rule that forwards only inside the network %s", n)
}

// forwardingRule names what the removal of the hub deletes.
func forwardingRule(leads string) string {
	if leads == fwFirewalld {
		return "policy " + vpnPolicy + " of firewalld with its forwarding rules (firewalld reloads for it, open connections stay)"
	}
	return "ufw forwarding rule"
}

func firewalldEgressSentence(n netip.Prefix, on bool) string {
	if !on {
		return fmt.Sprintf(" It is the last device that uses the internet through the hub, so qhost also stops forwarding and translating "+
			"that traffic: it deletes the two rules for it, for %s to the outside and for NAT, from the policy %s of firewalld.", n, vpnPolicy)
	}
	return fmt.Sprintf(" It is the first device that uses the internet through the hub, so the hub now forwards and translates the internet "+
		"traffic of such devices (NAT, the devices appear on the internet with the address of the hub): qhost adds two rules to the policy %s of "+
		"firewalld, one that forwards from the network %s to the outside and one with masquerade, in the running firewall and in the permanent "+
		"configuration. It all goes again with the last such device.", vpnPolicy, n)
}

// portPlan opens or closes the port of the hub like the firewall action, in the firewall leads.
func (h VPNHost) portPlan(leads string, open bool, port int) Plan {
	st := &firewallState{Port: port, Protocol: "udp", Reason: vpnhub.FirewallReason}
	if leads != fwFirewalld {
		return h.Firewall.ufwPortPlan(open, st)
	}
	st.Firewall = fwFirewalld
	return (&firewallChange{h: h.Firewall, open: open, st: st, pastRanges: !open}).plan("")
}

// newPortPart opens the port of a new hub and refuses one that is open already; firewalld would also take a port inside a
// range without adding it.
func (h VPNHost) newPortPart(port int) Plan {
	leads := h.Firewall.leading()
	p := h.portPlan(leads, true, port)
	if leads != fwFirewalld {
		return p
	}
	capture := p.Capture
	p.Capture = func(ctx context.Context) (json.RawMessage, error) {
		there, err := h.portAsWanted(ctx, leads, port, true)
		if err == nil && there {
			err = Refusef("port %d (udp) is already open in the default zone of firewalld; choose another port or close it first", port)
		}
		if err != nil {
			return nil, err
		}
		return capture(ctx)
	}
	return p
}

// portAsWanted says that the firewall leads has the port of the hub open, or closed, already.
func (h VPNHost) portAsWanted(ctx context.Context, leads string, port int, open bool) (bool, error) {
	if leads == fwFirewalld {
		return h.Firewall.hubPortAsWanted(ctx, port, open)
	}
	if err := h.Firewall.ufwLeads(ctx); err != nil {
		return false, err
	}
	ports, err := ufwPorts{h.Firewall.Env}.openPorts()
	if err != nil {
		return false, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	return slices.ContainsFunc(ports, func(o hostfirewall.OpenPort) bool { return o.Port == port && o.Protocol == "udp" }) == open, nil
}

// firewalldLeads refuses unless firewalld leads the firewall, like ufwLeads for ufw.
func (h FirewallHost) firewalldLeads(ctx context.Context) error {
	kind, err := h.backend(ctx)
	if err == nil && kind != fwFirewalld {
		return Refusef("this change is for firewalld, but %s leads the firewall of this host now, so qhost changes nothing", kind)
	}
	return err
}

// hubPortAsWanted says the port of the hub is open in the default zone, or closed, in both configurations already. A
// port inside a range of the zone counts as open; one that only one configuration has in a range is refused, since
// firewalld would keep the range and not the port.
func (h FirewallHost) hubPortAsWanted(ctx context.Context, port int, open bool) (bool, error) {
	if err := h.firewalldLeads(ctx); err != nil {
		return false, err
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, h.Env)
	if err != nil {
		return false, Refusef("the default zone of firewalld cannot be read: %v", err)
	}
	ports, err := h.firewalldPorts(ctx, zone)
	if err != nil {
		return false, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	listed, ranged := 0, 0
	for _, l := range []string{layerRuntime, layerPermanent} {
		switch {
		case slices.Contains(ports[l], fmt.Sprintf("%d/udp", port)):
			listed++
		case hostfirewall.FirewalldInRange(ports[l], port, "udp"):
			ranged++
		}
	}
	switch {
	case !open:
		return listed == 0, nil
	case listed+ranged == 2:
		return true, nil
	case ranged > 0:
		return false, Refusef("a range of ports in the zone %s holds port %d (udp) in only one of the running firewall and the permanent "+
			"configuration of firewalld; make both the same first", zone, port)
	}
	return false, nil
}

// noFirewalldRuleFor is noUFWRuleFor for firewalld: a zone or a direct rule that names the interface would no longer apply
// after the rename.
func (h VPNHost) noFirewalldRuleFor(ctx context.Context, iface string) error {
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, h.Firewall.Env, l == layerPermanent)
		if err != nil {
			return Refusef("the zones of firewalld cannot be read: %v", err)
		}
		if z := hostfirewall.FirewalldZoneOf(zones, iface); z != "" {
			return Refusef("firewalld has the interface %s in the zone %s (%s configuration), which would no longer apply after the rename to %s; "+
				"take it out of the zone first", iface, z, l, vpnhub.Interface)
		}
		out, err := h.Firewall.Env.Run(ctx, hostfirewall.FirewallCmd, layerArgs(l, "--direct", "--get-all-rules")...)
		if err != nil {
			return Refusef("the direct rules of firewalld cannot be read: %v", err)
		}
		if slices.Contains(strings.Fields(string(out)), iface) {
			return Refusef("firewalld has a direct rule for the interface %s, which would no longer apply after the rename to %s; "+
				"add the same rule for %s and delete the old one first", iface, vpnhub.Interface, vpnhub.Interface)
		}
	}
	return nil
}
