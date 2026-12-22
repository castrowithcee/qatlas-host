package hostchange

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// From version 2 on firewalld applies no policy to traffic between two interfaces that are in the default zone only
// because no zone names them, such as from one member of the VPN to another. There the default zone names the interface of
// the hub. The forwarding inside that zone would then let its other interfaces in on the VPN, so the policy vpnGuardPolicy
// from the zone to the zone rejects what goes to the network of the VPN. It comes right before the zones, after policies of
// somebody else, and does not touch other zones, such as that of Docker.
const (
	vpnGuardPolicy   = "qhost-vpn-guard"
	vpnGuardPriority = "-1"
)

func guardRule(n netip.Prefix) string {
	return fmt.Sprintf(`rule priority="-10" family="ipv4" destination address="%s" reject`, n)
}

// firewalldNeedsZone says this firewalld applies policies only to interfaces that a zone names.
func firewalldNeedsZone(ctx context.Context, env hostfirewall.Env) (bool, error) {
	out, err := env.Run(ctx, hostfirewall.FirewallCmd, "--version")
	if err != nil {
		return false, fmt.Errorf("the version of firewalld cannot be read: %w", err)
	}
	major, _, _ := strings.Cut(strings.TrimSpace(string(out)), ".")
	v, err := strconv.Atoi(major)
	if err != nil {
		return false, fmt.Errorf("the version of firewalld is not known: %q", strings.TrimSpace(string(out)))
	}
	return v >= 2, nil
}

// addHubZone puts the interface of the hub into the default zone and makes the guard, in the permanent configuration only,
// for the reload that follows.
func addHubZone(ctx context.Context, env hostfirewall.Env, n netip.Prefix) error {
	needs, err := firewalldNeedsZone(ctx, env)
	if err != nil || !needs {
		return err
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, env)
	if err != nil {
		return fmt.Errorf("the default zone of firewalld cannot be read: %w", err)
	}
	guard := "--policy=" + vpnGuardPolicy
	for _, args := range [][]string{
		{"--new-policy=" + vpnGuardPolicy},
		{guard, "--set-description=" + vpnhub.RouteComment},
		{guard, "--set-priority=" + vpnGuardPriority},
		{guard, "--add-ingress-zone=" + zone},
		{guard, "--add-egress-zone=" + zone},
		{guard, "--add-rich-rule=" + guardRule(n)},
		{"--zone=" + zone, "--add-interface=" + vpnhub.Interface},
	} {
		if err := firewallCmd(ctx, env, layerArgs(layerPermanent, args...)...); err != nil {
			return err
		}
	}
	return nil
}

// removeHubZone takes the interface out of its zone in both configurations and deletes the guard in the permanent one; what
// is gone is passed over. It says whether the guard was there, which a reload takes out of the running firewall.
func removeHubZone(ctx context.Context, env hostfirewall.Env) (bool, error) {
	guarded := false
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, env, l == layerPermanent)
		if err != nil {
			return false, err
		}
		if z := hostfirewall.FirewalldZoneOf(zones, vpnhub.Interface); z != "" {
			if err := firewallCmd(ctx, env, layerArgs(l, "--zone="+z, "--remove-interface="+vpnhub.Interface)...); err != nil {
				return false, err
			}
		}
		policies, err := hostfirewall.FirewalldPolicies(ctx, env, l == layerPermanent)
		if err != nil {
			return false, err
		}
		if _, ok := hostfirewall.FindFirewalld(policies, vpnGuardPolicy); !ok {
			continue
		}
		guarded = true
		if l == layerPermanent {
			if err := firewallCmd(ctx, env, "--permanent", "--delete-policy="+vpnGuardPolicy); err != nil {
				return false, err
			}
		}
	}
	return guarded, nil
}

// hubZoneRefusal refuses a new hub where a zone or a policy of somebody else has the names it needs.
func hubZoneRefusal(ctx context.Context, env hostfirewall.Env) error {
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, env, l == layerPermanent)
		if err != nil {
			return Refusef("the zones of firewalld cannot be read: %v", err)
		}
		if z := hostfirewall.FirewalldZoneOf(zones, vpnhub.Interface); z != "" {
			return Refusef("firewalld already has the interface %s in the zone %s (%s configuration); take it out of the zone first", vpnhub.Interface, z, l)
		}
		policies, err := hostfirewall.FirewalldPolicies(ctx, env, l == layerPermanent)
		if err != nil {
			return Refusef("the policies of firewalld cannot be read: %v", err)
		}
		if _, ok := hostfirewall.FindFirewalld(policies, vpnGuardPolicy); ok {
			return Refusef("firewalld already has a policy %s: qhost does not take over a policy it did not make", vpnGuardPolicy)
		}
	}
	return nil
}

// checkHubZone wants the interface in a zone with the guard in both configurations where this firewalld needs it, and
// neither of them otherwise.
func checkHubZone(ctx context.Context, env hostfirewall.Env, n netip.Prefix, want bool) error {
	if want {
		needs, err := firewalldNeedsZone(ctx, env)
		if err != nil {
			return err
		}
		want = needs
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, env, l == layerPermanent)
		if err != nil {
			return err
		}
		policies, err := hostfirewall.FirewalldPolicies(ctx, env, l == layerPermanent)
		if err != nil {
			return err
		}
		zone := hostfirewall.FirewalldZoneOf(zones, vpnhub.Interface)
		guard, there := hostfirewall.FindFirewalld(policies, vpnGuardPolicy)
		switch {
		case !want && (zone != "" || there):
			return fmt.Errorf("the %s configuration of firewalld still has the interface %s or the policy %s after the change", l, vpnhub.Interface, vpnGuardPolicy)
		case want && (zone == "" || strings.Join(guard.Items["rich rules"], "\n") != guardRule(n)):
			return fmt.Errorf("the %s configuration of firewalld lacks the interface %s or the policy %s after the change", l, vpnhub.Interface, vpnGuardPolicy)
		}
	}
	return nil
}
