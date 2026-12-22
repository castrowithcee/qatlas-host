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

// Where firewalld leads the firewall, the forwarding of the hub is one policy of firewalld, vpnPolicy, from ANY to ANY
// with rules for the network of the VPN only. The interface of the hub is in the default zone, by name only where firewalld
// needs it (vpn_firewalld_zone.go), so what reaches the host itself over
// the VPN is what the default zone lets in, as with ufw. The policy knows the network by its addresses: firewalld 1.x
// applies a policy that names a zone only to the interfaces the zone lists, which an interface of wg-quick never is, and
// the forwarding inside the default zone would let every interface of that zone in on the VPN.
//
// The rules of the policy come before every zone and other policy: traffic inside the network passes, that of a device
// into the internet only while a device needs it, and everything else from the network is rejected. What firewalld or
// Docker lets into the network from elsewhere, such as from a container of this host, stays with their rules.
//
// A new policy needs a reload of firewalld (firewalld_reload.go); the rules inside it change in the running firewall and
// in the permanent configuration without one. NAT is a rule of the policy too, so the configuration of the interface has
// no PostUp and no iptables rule there.
//
// Docker sets the policy of the chain FORWARD of iptables to DROP when it turns forwarding on, and what one table of
// netfilter drops no other can let pass. Where it is DROP, direct rules of firewalld accept the same traffic in that
// chain; firewalld writes them again when a reload empties it.
const (
	vpnPolicy         = "qhost-vpn"
	vpnPolicyPriority = "-100"

	// stepVPNFirewalld is the built-in step of the hub under firewalld, run as root by qhost itself:
	//
	//	forward-on <network>    puts the interface into its zone where firewalld needs it, reloads firewalld for that and the
	//	                        policy the commands before it made, and adds the direct rules where the chain FORWARD of
	//	                        iptables drops
	//	forward-off <network>   takes the direct rules, the zone and the policy away and reloads; what is gone is passed over
	//	internet-on <network>   adds the direct rules for the internet traffic of devices where that chain drops
	//	internet-off <network>  takes those rules and the ones in the policy away; what is gone is passed over
	stepVPNFirewalld = "vpn-firewalld"
)

// vpnFirewalldEnv runs firewall-cmd and iptables for the step; tests replace it.
var vpnFirewalldEnv = hostfirewall.SystemEnv

// policyRules are the rich rules of the policy, as firewalld writes them: those that forward inside the network, or with
// internet those for the internet traffic of the devices.
func policyRules(n netip.Prefix, internet bool) []string {
	if internet {
		return []string{
			fmt.Sprintf(`rule priority="-20" family="ipv4" source address="%s" accept`, n),
			fmt.Sprintf(`rule family="ipv4" source address="%s" destination NOT address="%s" masquerade`, n, n),
		}
	}
	return []string{
		fmt.Sprintf(`rule priority="-30" family="ipv4" source address="%s" destination address="%s" accept`, n, n),
		fmt.Sprintf(`rule priority="-10" family="ipv4" source address="%s" reject`, n),
	}
}

// directRules are the rules for the chain FORWARD of iptables, as firewall-cmd takes and lists them.
func directRules(n netip.Prefix, internet bool) []string {
	const chain, iface = "ipv4 filter FORWARD 0 ", vpnhub.Interface
	if internet {
		return []string{
			chain + fmt.Sprintf("-i %s -s %s -j ACCEPT", iface, n),
			chain + fmt.Sprintf("-o %s -d %s -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT", iface, n),
		}
	}
	return []string{chain + fmt.Sprintf("-i %s -o %s -s %s -d %s -j ACCEPT", iface, iface, n, n)}
}

// layerArgs put the option for the permanent configuration in front of the arguments of firewall-cmd.
func layerArgs(layer string, args ...string) []string {
	if layer == layerPermanent {
		return append([]string{"--permanent"}, args...)
	}
	return args
}

// policyCommands make the policy with its rules, or with internet add the rules for the devices to it, and end with the
// built-in step; without add the step alone does it, since it passes over what is gone.
func policyCommands(n netip.Prefix, add, internet bool) []Command {
	what, verb := "forward", "-off"
	if internet {
		what = "internet"
	}
	var cmds []Command
	run := func(args ...string) {
		cmds = append(cmds, Command{Argv: append([]string{hostfirewall.FirewallCmd}, args...)})
	}
	if add {
		verb = "-on"
		layers := []string{layerPermanent}
		if internet {
			layers = []string{layerRuntime, layerPermanent}
		} else {
			run("--permanent", "--new-policy="+vpnPolicy)
			for _, o := range []string{"--set-description=" + vpnhub.RouteComment, "--set-priority=" + vpnPolicyPriority, "--add-ingress-zone=ANY", "--add-egress-zone=ANY"} {
				run("--permanent", "--policy="+vpnPolicy, o)
			}
		}
		for _, l := range layers {
			for _, r := range policyRules(n, internet) {
				run(layerArgs(l, "--policy="+vpnPolicy, "--add-rich-rule="+r)...)
			}
		}
	}
	return append(cmds, Command{Argv: []string{stepVPNFirewalld, what + verb, n.String()}, Builtin: true})
}

// policyPart is ufwRoutePart for a host that firewalld leads.
func (h VPNHost) policyPart(n netip.Prefix, add, internet bool) Plan {
	return Plan{
		Commands: policyCommands(n, add, internet),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.Firewall.firewalldLeads(ctx); err != nil {
				return nil, err
			}
			there, err := h.policyLayers(ctx)
			switch {
			case err != nil:
				return nil, Refusef("the policies of firewalld cannot be read: %v", err)
			case add && !internet && len(there) > 0:
				return nil, Refusef("firewalld already has a policy %s: qhost does not take over a policy it did not make", vpnPolicy)
			case add && internet && len(there) < 2 && h.hubThere():
				return nil, Refusef("the policy %s of firewalld, which forwards the traffic of the hub, is missing in the running firewall or in the "+
					"permanent configuration; take the hub away and set it up again", vpnPolicy)
			case !add && len(there) == 0:
				return json.RawMessage(noFileState), nil // nothing to delete, as after a policy taken away by hand
			}
			if add && !internet {
				if err := hubZoneRefusal(ctx, h.Firewall.Env); err != nil {
					return nil, err
				}
			}
			return json.Marshal(vpnRouteState{Network: n.String(), Add: add, Firewall: fwFirewalld})
		},
		Check: func(ctx context.Context) error { return h.checkPolicy(ctx, n, add, internet) },
	}
}

func (h VPNHost) hubThere() bool {
	st, err := vpnhub.Read(h.statePath())
	return err != nil || st.Hub != nil
}

// policyLayers are the rich rules of the policy in each configuration of firewalld that has it.
func (h VPNHost) policyLayers(ctx context.Context) (map[string][]string, error) {
	return policyLayers(ctx, h.Firewall.Env)
}

func policyLayers(ctx context.Context, env hostfirewall.Env) (map[string][]string, error) {
	out := map[string][]string{}
	for _, l := range []string{layerRuntime, layerPermanent} {
		policies, err := hostfirewall.FirewalldPolicies(ctx, env, l == layerPermanent)
		if err != nil {
			return nil, err
		}
		if p, ok := hostfirewall.FindFirewalld(policies, vpnPolicy); ok {
			out[l] = p.Items["rich rules"]
		}
	}
	return out, nil
}

// checkPolicy wants the rules in both configurations, or in none.
func (h VPNHost) checkPolicy(ctx context.Context, n netip.Prefix, want, internet bool) error {
	there, err := h.policyLayers(ctx)
	if err != nil {
		return err
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		for _, r := range policyRules(n, internet) {
			if slices.Contains(there[l], r) != want {
				return fmt.Errorf("the policy %s in the %s configuration of firewalld does not forward for %s as wanted after the change", vpnPolicy, l, n)
			}
		}
		if _, ok := there[l]; ok && !want && !internet {
			return fmt.Errorf("the %s configuration of firewalld still has the policy %s after the change", l, vpnPolicy)
		}
	}
	if internet {
		return nil
	}
	return checkHubZone(ctx, h.Firewall.Env, n, want)
}

func runVPNFirewalldStep(c Command) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", stepVPNFirewalld)
	if len(c.Argv) != 3 {
		return bad
	}
	n, err := vpnhub.CheckNetwork(c.Argv[2])
	if err != nil {
		return bad
	}
	ctx, env := context.Background(), vpnFirewalldEnv()
	// Docker sets DROP again some time after a reload, so it is read before.
	drops := forwardDrops(ctx, env)
	switch c.Argv[1] {
	case "forward-on":
		if err := addHubZone(ctx, env, n); err != nil {
			return err
		}
		if err := reloadFirewalld(ctx, env); err != nil {
			return err
		}
		return addDirectRules(ctx, env, n, false, drops)
	case "internet-on":
		return addDirectRules(ctx, env, n, true, drops)
	case "forward-off":
		if err := removeDirectRules(ctx, env, append(directRules(n, true), directRules(n, false)...)); err != nil {
			return err
		}
		guarded, err := removeHubZone(ctx, env)
		if err != nil {
			return err
		}
		return removePolicy(ctx, env, guarded)
	case "internet-off":
		if err := removeDirectRules(ctx, env, directRules(n, true)); err != nil {
			return err
		}
		return removePolicyRules(ctx, env, policyRules(n, true))
	}
	return bad
}

// forwardDrops says iptables is there and its chain FORWARD drops what no rule accepts.
func forwardDrops(ctx context.Context, env hostfirewall.Env) bool {
	out, err := env.Run(ctx, "iptables", "-w", "-S", "FORWARD")
	return err == nil && slices.Contains(strings.Split(string(out), "\n"), "-P FORWARD DROP")
}

func addDirectRules(ctx context.Context, env hostfirewall.Env, n netip.Prefix, internet, drops bool) error {
	if !drops {
		return nil
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		for _, r := range directRules(n, internet) {
			if err := firewallCmd(ctx, env, layerArgs(l, append([]string{"--direct", "--add-rule"}, strings.Fields(r)...)...)...); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeDirectRules(ctx context.Context, env hostfirewall.Env, rules []string) error {
	for _, l := range []string{layerRuntime, layerPermanent} {
		out, err := env.Run(ctx, hostfirewall.FirewallCmd, layerArgs(l, "--direct", "--get-all-rules")...)
		if err != nil {
			return fmt.Errorf("the direct rules of firewalld cannot be read: %w", err)
		}
		there := strings.Split(string(out), "\n")
		for _, r := range rules {
			if !slices.Contains(there, r) {
				continue
			}
			if err := firewallCmd(ctx, env, layerArgs(l, append([]string{"--direct", "--remove-rule"}, strings.Fields(r)...)...)...); err != nil {
				return err
			}
		}
	}
	return nil
}

// removePolicy deletes the policy; firewalld is reloaded only when it had one or with reload.
func removePolicy(ctx context.Context, env hostfirewall.Env, reload bool) error {
	there, err := policyLayers(ctx, env)
	if err != nil || len(there) == 0 && !reload {
		return err
	}
	if _, ok := there[layerPermanent]; ok {
		if err := firewallCmd(ctx, env, "--permanent", "--delete-policy="+vpnPolicy); err != nil {
			return err
		}
	}
	return reloadFirewalld(ctx, env)
}

func removePolicyRules(ctx context.Context, env hostfirewall.Env, rules []string) error {
	there, err := policyLayers(ctx, env)
	if err != nil {
		return err
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		for _, r := range rules {
			if !slices.Contains(there[l], r) {
				continue
			}
			if err := firewallCmd(ctx, env, layerArgs(l, "--policy="+vpnPolicy, "--remove-rich-rule="+r)...); err != nil {
				return err
			}
		}
	}
	return nil
}
