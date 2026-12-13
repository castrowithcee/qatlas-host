package firewall

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
)

// ruleset is the input path of one address family, reduced to what decides whether a new connection to a port is
// let through: the rules in order and the policy at the end.
type ruleset struct {
	accept bool
	rules  []rule
}

// rule decides for the ports it names (all when ports is empty) of a protocol (all when empty). scoped says it holds
// for some senders only. unclear is a rule qhost could not read to the end, such as a jump to another chain: it
// might decide for every port it could match.
type rule struct {
	proto   string
	ports   []portRange
	accept  bool
	scoped  bool
	unclear bool
	// jump is the chain a jump or goto leads to; the rule counts only when that chain does something.
	jump string
}

type portRange struct{ lo, hi int }

// rulesets holds both families; a nil family was not read.
type rulesets struct{ v4, v6 *ruleset }

// significant reports whether the rules change anything about a host without a firewall.
func (r *ruleset) significant() bool { return r != nil && (!r.accept || len(r.rules) > 0) }

func (r rule) matches(proto string, port int) bool {
	if r.proto != "" && r.proto != proto {
		return false
	}
	if len(r.ports) == 0 {
		return true
	}
	for _, p := range r.ports {
		if port >= p.lo && port <= p.hi {
			return true
		}
	}
	return false
}

// reach goes through the rules in order: the first one that matches decides.
func (r *ruleset) reach(proto string, port int) (Reach, string) {
	if r == nil {
		return ReachUnknown, "the rules of this address family could not be read"
	}
	for _, ru := range r.rules {
		if !ru.matches(proto, port) {
			continue
		}
		switch {
		case ru.unclear:
			return ReachUnknown, "a rule that qhost cannot assess decides this port"
		case ru.accept && ru.scoped:
			return ReachLimited, "a rule lets only some senders through"
		case ru.accept:
			return ReachOpen, "a rule lets it through"
		case !ru.scoped:
			return ReachBlocked, "a rule blocks it"
		}
	}
	if r.accept {
		return ReachOpen, "no rule blocks it and the default lets it through"
	}
	return ReachBlocked, "no rule lets it through and the default blocks it"
}

// reach judges an address; a wildcard of IPv6 also takes IPv4, so both families count.
func (rs rulesets) reach(addr netip.Addr, proto string, port int) (Reach, string) {
	switch {
	case addr.Is4():
		return rs.v4.reach(proto, port)
	case !addr.IsUnspecified():
		return rs.v6.reach(proto, port)
	}
	r4, n4 := rs.v4.reach(proto, port)
	r6, _ := rs.v6.reach(proto, port)
	switch {
	case r4 == r6:
		return r4, n4
	case r4 == ReachUnknown || r6 == ReachUnknown:
		return ReachUnknown, "IPv4 and IPv6 cannot both be assessed"
	}
	return ReachLimited, "IPv4: " + string(r4) + ", IPv6: " + string(r6)
}

// readRules reads the rules of the firewall, as root only.
func readRules(ctx context.Context, env Env, kind Kind) (*rulesets, RulesState) {
	if !env.Root() {
		return nil, RulesNeedRoot
	}
	var (
		rs  *rulesets
		err error
	)
	switch kind {
	case KindUFW:
		rs, err = ufwRules(ctx, env)
	case KindFirewalld:
		rs, err = firewalldRules(ctx, env)
	case KindNftables:
		rs, err = nftRules(ctx, env)
	case KindIptables, KindPlesk:
		rs, err = iptablesRules(ctx, env)
	default:
		return nil, RulesUnsupported
	}
	if err != nil {
		return nil, RulesFailed
	}
	return rs, RulesRead
}

// parsePorts reads "22", "80,443", "6000:6010" and "6000-6010".
func parsePorts(s string) ([]portRange, bool) {
	var out []portRange
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		lo, hi, isRange := strings.Cut(strings.Replace(part, ":", "-", 1), "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return nil, false
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				return nil, false
			}
		}
		out = append(out, portRange{a, b})
	}
	return out, len(out) > 0
}

func anySource(s string) bool {
	return s == "0.0.0.0/0" || s == "::/0" || s == "anywhere" || s == "Anywhere"
}
