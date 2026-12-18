package firewall

import (
	"context"
	"regexp"
	"strconv"
)

// RuleList is the input path of the firewall of the host as qhost reads it, one entry for each address family that was
// read. It holds numbers and fixed words only: no comment, no sender and no name of a chain.
type RuleList struct {
	IPv4 *FamilyRules `json:"ipv4,omitempty"`
	IPv6 *FamilyRules `json:"ipv6,omitempty"`
}

// FamilyRules are the rules of one address family in the order they decide; Default decides what no rule matches.
type FamilyRules struct {
	Default string `json:"default"`
	Rules   []Rule `json:"rules"`
}

// Rule lets a new connection in or blocks it. An empty Protocol or no Ports stands for all. Limited holds for some
// senders or interfaces only, and Unclear is a rule qhost cannot read to the end, such as a jump to another chain.
type Rule struct {
	Action   string   `json:"action"`
	Protocol string   `json:"protocol,omitempty"`
	Ports    []string `json:"ports,omitempty"`
	Limited  bool     `json:"limited,omitempty"`
	Unclear  bool     `json:"unclear,omitempty"`
}

// The actions of a rule and of a default.
const (
	ActionAllow = "allow"
	ActionBlock = "block"
)

// ReadRuleList reads the rules of the firewall that leads the host, which needs root.
func ReadRuleList(ctx context.Context, env Env) (RuleList, RulesState) {
	d := detect(ctx, env)
	rs, state := d.loaded, RulesRead
	if rs == nil {
		rs, state = readRules(ctx, env, d.kind)
	}
	if rs == nil {
		return RuleList{}, state
	}
	return RuleList{IPv4: rs.v4.list(), IPv6: rs.v6.list()}, state
}

// protocolWord is a protocol as the firewalls name it.
var protocolWord = regexp.MustCompile(`^[a-z0-9-]{1,16}$`)

func (r *ruleset) list() *FamilyRules {
	if r == nil {
		return nil
	}
	out := &FamilyRules{Default: action(r.accept), Rules: []Rule{}}
	for _, ru := range r.rules {
		item := Rule{Action: action(ru.accept), Protocol: ru.proto, Limited: ru.scoped, Unclear: ru.unclear}
		if ru.proto != "" && !protocolWord.MatchString(ru.proto) {
			item.Protocol, item.Unclear = "", true
		}
		for _, p := range ru.ports {
			ports := strconv.Itoa(p.lo)
			if p.hi != p.lo {
				ports += "-" + strconv.Itoa(p.hi)
			}
			item.Ports = append(item.Ports, ports)
		}
		out.Rules = append(out.Rules, item)
	}
	return out
}

func action(accept bool) string {
	if accept {
		return ActionAllow
	}
	return ActionBlock
}
