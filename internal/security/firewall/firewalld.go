package firewall

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// firewalldRules reads the default zone of firewalld, the zone of every network interface that no other zone names,
// as 'firewall-cmd --list-all' reports it for the running firewall, and the ports of the services it lets in. Zones
// bound to other interfaces or to source addresses are not read.
func firewalldRules(ctx context.Context, env Env) (*rulesets, error) {
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, env)
	if err != nil {
		return nil, err
	}
	out, err := env.Run(ctx, hostfirewall.FirewallCmd, "--zone="+zone, "--list-all")
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd --list-all: %w", err)
	}
	info, rich := parseFirewalldInfo(string(out))
	services := map[string][]rule{}
	for _, name := range append(strings.Fields(info["services"]), richServices(rich)...) {
		if _, done := services[name]; !done {
			services[name] = serviceRules(ctx, env, name)
		}
	}
	return firewalldRulesets(info, rich, services), nil
}

// firewalldOpenPorts are the single ports of the default zone in the running firewall, with their kept reasons.
func firewalldOpenPorts(ctx context.Context, env Env, kept []hostfirewall.PortReason) []hostfirewall.OpenPort {
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, env)
	if err != nil {
		return nil
	}
	ports, err := hostfirewall.FirewalldPorts(ctx, env, zone, false)
	if err != nil {
		return nil
	}
	return hostfirewall.FirewalldOpenPorts(ports, kept)
}

// parseFirewalldInfo reads the "key: value" lines of a zone or a service and the rich rules below "rich rules:".
func parseFirewalldInfo(text string) (map[string]string, []string) {
	info := map[string]string{}
	var rich []string
	inRich := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if inRich && strings.HasPrefix(t, "rule ") {
			rich = append(rich, t)
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok || t == line {
			continue // the name of the zone or service
		}
		info[k] = strings.TrimSpace(v)
		inRich = k == "rich rules"
	}
	return info, rich
}

// serviceRules are the accept rules of a service; a service qhost cannot read, or one that includes others, is unclear.
func serviceRules(ctx context.Context, env Env, name string) []rule {
	out, err := env.Run(ctx, hostfirewall.FirewallCmd, "--info-service="+name)
	if err != nil {
		return []rule{{unclear: true}}
	}
	info, _ := parseFirewalldInfo(string(out))
	if info["includes"] != "" {
		return []rule{{unclear: true}}
	}
	var rules []rule
	for _, p := range strings.Fields(info["ports"]) {
		rules = append(rules, portRule(p))
	}
	return rules
}

// portRule reads "8080/tcp" or "6000-6010/udp" as an accept rule for everyone.
func portRule(s string) rule {
	spec, proto, _ := strings.Cut(s, "/")
	ports, ok := parsePorts(spec)
	if !ok {
		return rule{unclear: true}
	}
	return rule{proto: proto, ports: ports, accept: true}
}

// firewalldRulesets orders the rules as firewalld decides: forwarded ports first, then the rich rules that reject or
// drop, then what the zone lets everyone in on, then the rich rules that accept; the target of the zone decides the rest.
func firewalldRulesets(info map[string]string, rich []string, services map[string][]rule) *rulesets {
	v4, v6 := &ruleset{accept: info["target"] == "ACCEPT"}, &ruleset{accept: info["target"] == "ACCEPT"}
	var both, allow []rule
	for _, f := range strings.Fields(info["forward-ports"]) {
		both = append(both, forwardRule(f))
	}
	if info["source-ports"] != "" {
		both = append(both, rule{unclear: true})
	}
	for _, p := range strings.Fields(info["ports"]) {
		allow = append(allow, portRule(p))
	}
	for _, p := range strings.Fields(info["protocols"]) {
		allow = append(allow, rule{proto: p, accept: true})
	}
	for _, s := range strings.Fields(info["services"]) {
		allow = append(allow, services[s]...)
	}
	deny4, deny6 := richRules(rich, services, false)
	accept4, accept6 := richRules(rich, services, true)
	v4.rules = slices.Concat(both, deny4, allow, accept4)
	v6.rules = slices.Concat(both, deny6, allow, accept6)
	return &rulesets{v4, v6}
}

// richRules are the rich rules that accept, or those that reject or drop, for each address family.
func richRules(rich []string, services map[string][]rule, accept bool) (v4, v6 []rule) {
	for _, r := range rich {
		rules, family, accepts, ok := richRule(r, services)
		if !ok || accepts != accept {
			continue
		}
		if family != "ipv6" {
			v4 = append(v4, rules...)
		}
		if family != "ipv4" {
			v6 = append(v6, rules...)
		}
	}
	return v4, v6
}

// forwardRule reads "port=80:proto=tcp:toport=8080:toaddr=": the port goes elsewhere, which qhost does not assess.
func forwardRule(s string) rule {
	r := rule{unclear: true}
	for _, part := range strings.Split(s, ":") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "port":
			r.ports, _ = parsePorts(v)
		case "proto":
			r.proto = v
		}
	}
	return r
}

var (
	richFamily   = regexp.MustCompile(`family="(ipv4|ipv6)"`)
	richPort     = regexp.MustCompile(`\sport port="([0-9-]+)" protocol="(\w+)"`)
	richService  = regexp.MustCompile(`\sservice name="([^"]+)"`)
	richProtocol = regexp.MustCompile(`\sprotocol value="(\w+)"`)
	richAction   = regexp.MustCompile(`\s(accept|reject|drop)(\s|$)`)
	richOther    = regexp.MustCompile(`\s(forward-port|source-port|masquerade)(\s|$)`)
	richICMP     = regexp.MustCompile(`\s(icmp-block|icmp-type)(\s|$)`)
)

func richServices(rich []string) []string {
	var out []string
	for _, r := range rich {
		if m := richService.FindStringSubmatch(r); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// richRule reads one rich rule. ok is false for a rule that decides nothing for a port, such as one that only logs or
// one for ICMP. A rule with a source or destination holds for some senders only.
func richRule(r string, services map[string][]rule) (rules []rule, family string, accept, ok bool) {
	action := richAction.FindStringSubmatch(r)
	if action == nil || richICMP.MatchString(r) {
		return nil, "", false, false
	}
	if m := richFamily.FindStringSubmatch(r); m != nil {
		family = m[1]
	}
	accept = action[1] == "accept"
	scoped := strings.Contains(r, " source ") || strings.Contains(r, " destination ")
	switch m := richPort.FindStringSubmatch(r); {
	case richOther.MatchString(r):
		rules = []rule{{unclear: true}}
	case m != nil:
		rules = []rule{portRule(m[1] + "/" + m[2])}
	case richService.MatchString(r):
		rules = slices.Clone(services[richService.FindStringSubmatch(r)[1]])
	case richProtocol.MatchString(r):
		rules = []rule{{proto: richProtocol.FindStringSubmatch(r)[1]}}
	default:
		rules = []rule{{}}
	}
	for i := range rules {
		rules[i].accept, rules[i].scoped = accept, scoped
	}
	return rules, family, accept, true
}
