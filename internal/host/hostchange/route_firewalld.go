package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// Where firewalld leads the firewall, a route to the host opens its port with a rich rule of the default zone for the
// network of the proxy, in the running firewall and in the permanent configuration, as firewall.open does with a port.
// The reason goes into hostfirewall.ReasonsFile, unless the port has one there already. The network of the proxy is
// qhost's own, so a rule of exactly this form is taken as the rule of a route when the last route to the port goes.

// richRuleOf is the rule as firewalld lists it.
func richRuleOf(r fromRule) string {
	return fmt.Sprintf(`rule family="ipv4" source address="%s" port port="%d" protocol="%s" accept`, r.CIDR, r.Port, r.Protocol)
}

// richRuleCommands add or remove the rule in the configurations of the zone.
func richRuleCommands(zone string, layers []string, open bool, r fromRule) []Command {
	op := "--remove-rich-rule="
	if open {
		op = "--add-rich-rule="
	}
	var cmds []Command
	for _, l := range layers {
		argv := []string{hostfirewall.FirewallCmd}
		if l == layerPermanent {
			argv = append(argv, "--permanent")
		}
		cmds = append(cmds, Command{Argv: append(argv, "--zone="+zone, op+richRuleOf(r))})
	}
	return cmds
}

// richRuleLayers are the configurations of the zone that hold the rule, or with there false those that lack it.
func (h FirewallHost) richRuleLayers(ctx context.Context, zone string, r fromRule, there bool) ([]string, error) {
	var out []string
	for _, l := range []string{layerRuntime, layerPermanent} {
		rules, err := hostfirewall.FirewalldRichRules(ctx, h.Env, zone, l == layerPermanent)
		if err != nil {
			return nil, err
		}
		if slices.Contains(rules, richRuleOf(r)) == there {
			out = append(out, l)
		}
	}
	return out, nil
}

// decideFirewalld chooses the configurations of the default zone to open or close the port in, nil when none changes.
func (c *routeHost) decideFirewalld(ctx context.Context, port int) (*routeRule, error) {
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, c.h.Env)
	if err != nil {
		return nil, Refusef("the default zone of firewalld cannot be read: %v", err)
	}
	rule := routeRuleOf(port, routeReason(c.domain))
	layers, err := c.h.richRuleLayers(ctx, zone, rule, c.remove)
	if err != nil {
		return nil, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	if len(layers) == 0 {
		return nil, nil
	}
	reasons, _, err := hostfirewall.ReadReasons(c.h.Env.FS)
	if err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	if c.remove {
		if err := c.h.refuseSSHPort(ctx, port); err != nil {
			return nil, err
		}
		if cur := hostfirewall.ReasonOf(reasons, rule.Protocol, port); strings.HasPrefix(cur, routeReasonPrefix) {
			rule.Reason = cur
		}
		return &routeRule{Rule: rule, Op: "close", Zone: zone, Layers: layers}, nil
	}
	if _, err := os.Stat(c.h.Root + reasonsDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it. It keeps the reasons of ports there, since firewalld has no comment per rule", reasonsDir)
	}
	return &routeRule{Rule: rule, Op: "open", Zone: zone, Layers: layers}, nil
}

// reasonCommands write the file of reasons with the reason of the rule, or without it. A reason that no route gave
// stays, and nothing is written when the file is as it should be or cannot be read.
func (h FirewallHost) reasonCommands(open bool, r fromRule) []Command {
	reasons, _, err := hostfirewall.ReadReasons(h.Env.FS)
	if err != nil {
		return nil
	}
	cur := hostfirewall.ReasonOf(reasons, r.Protocol, r.Port)
	switch {
	case open && cur == "" && r.Reason != "":
		reasons = append(reasons, hostfirewall.PortReason{Port: r.Port, Protocol: r.Protocol, Reason: r.Reason})
	case !open && strings.HasPrefix(cur, routeReasonPrefix):
		reasons = slices.DeleteFunc(reasons, func(p hostfirewall.PortReason) bool { return p.Port == r.Port && p.Protocol == r.Protocol })
	default:
		return nil
	}
	in, _ := json.Marshal(writeInput{Content: hostfirewall.ReasonsFileContent(reasons)})
	return []Command{{Argv: []string{stepFileWrite, h.reasonsPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
}

// commands open or close the port for the proxy, in the firewall the rule belongs to.
func (r routeRule) commands(h FirewallHost, open bool) []Command {
	switch {
	case r.OnlyReason:
		return h.reasonCommands(open, r.Rule)
	case r.Zone != "":
		return append(richRuleCommands(r.Zone, r.Layers, open, r.Rule), h.reasonCommands(open, r.Rule)...)
	case open:
		return []Command{fromAllowCommand(r.Rule)}
	}
	return []Command{fromDeleteCommand(r.Rule)}
}

// check says the firewall shows the port open or closed for the proxy as it should be after the change.
func (r routeRule) check(ctx context.Context, h FirewallHost, open bool) error {
	if r.Zone == "" {
		return h.checkFrom(ctx, open, r.Rule)
	}
	there, err := h.richRuleLayers(ctx, r.Zone, r.Rule, true)
	if err != nil {
		return err
	}
	for _, l := range r.Layers {
		if slices.Contains(there, l) != open {
			return fmt.Errorf("the %s configuration of the zone %s of firewalld does not have port %d (%s) for %s as it should be after the change",
				l, r.Zone, r.Rule.Port, r.Rule.Protocol, r.Rule.CIDR)
		}
	}
	return nil
}

// usable refuses a recorded rule that cannot be taken back.
func (r routeRule) usable() error {
	bad := errors.New("the recorded firewall rule is not usable")
	if checkFromRule(r.Rule) != nil || (r.Op != "open" && r.Op != "close") {
		return bad
	}
	if (r.Zone != "" || len(r.Layers) > 0) && (!hostfirewall.ValidZone(r.Zone) || !validLayers(r.Layers)) {
		return bad
	}
	return nil
}
