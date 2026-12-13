package firewall

import (
	"context"
	"strings"
)

// iptablesRules reads the input chain of iptables and, when ip6tables answers, of ip6tables.
func iptablesRules(ctx context.Context, env Env) (*rulesets, error) {
	out, err := env.Run(ctx, "iptables", "-S", "INPUT")
	if err != nil {
		return nil, err
	}
	rs := &rulesets{v4: parseIptables(string(out))}
	rs.v4.rules = iptResolver{ctx, env, "iptables", map[string]bool{}}.prune(rs.v4.rules)
	if out6, err := env.Run(ctx, "ip6tables", "-S", "INPUT"); err == nil {
		rs.v6 = parseIptables(string(out6))
		rs.v6.rules = iptResolver{ctx, env, "ip6tables", map[string]bool{}}.prune(rs.v6.rules)
	}
	return rs, nil
}

// iptResolver drops the jumps into chains that do nothing, such as the empty chains ufw leaves behind. A chain that
// cannot be read counts as effective, as does any doubt. A cycle adds nothing by itself; path holds the chains being read.
type iptResolver struct {
	ctx     context.Context
	env     Env
	program string
	path    map[string]bool
}

func (r iptResolver) prune(rules []rule) []rule {
	var kept []rule
	for _, ru := range rules {
		if ru.jump == "" || r.effective(ru.jump) {
			kept = append(kept, ru)
		}
	}
	return kept
}

func (r iptResolver) effective(chain string) bool {
	if r.path[chain] {
		return false
	}
	r.path[chain] = true
	defer delete(r.path, chain)
	out, err := r.env.Run(r.ctx, r.program, "-S", chain)
	if err != nil {
		return true
	}
	return len(r.prune(parseIptables(string(out)).rules)) > 0
}

// parseIptables reads the output of 'iptables -S INPUT'. A rule is read as far as the options below go; any
// other option, or a jump to another chain, makes it unclear, because it may decide for ports qhost cannot name.
func parseIptables(text string) *ruleset {
	rs := &ruleset{accept: true}
	for _, line := range trimLines([]byte(text)) {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "-P":
			rs.accept = f[2] == "ACCEPT"
		case len(f) > 2 && f[0] == "-A":
			if ru, ok := parseIptablesRule(f[2:]); ok {
				rs.rules = append(rs.rules, ru)
			}
		}
	}
	return rs
}

// iptState is a rule while its options are read. skip drops a rule that cannot let a new connection to a port through.
type iptState struct {
	ru     rule
	target string
	skip   bool
}

// iptOptions are the options qhost reads, each with its value. -m and --comment only name a module or text.
var iptOptions = map[string]func(s *iptState, v string){
	"-p": func(s *iptState, v string) { s.ru.proto = v },
	"--dport": func(s *iptState, v string) {
		var ok bool
		if s.ru.ports, ok = parsePorts(v); !ok {
			s.ru.unclear = true
		}
	},
	"-s": func(s *iptState, v string) { s.ru.scoped = s.ru.scoped || !anySource(v) },
	"-i": func(s *iptState, v string) {
		s.skip = s.skip || v == "lo"
		s.ru.scoped = true
	},
	// Only a rule for new connections lets a port through; one for established ones does not.
	"--ctstate": func(s *iptState, v string) { s.skip = s.skip || !strings.Contains(v, "NEW") },
	"-j":        func(s *iptState, v string) { s.target = v },
	"-g":        func(s *iptState, v string) { s.target = v },
	"-m":        func(*iptState, string) {},
	"--comment": func(*iptState, string) {},
	// The answer of a REJECT, which blocks either way.
	"--reject-with": func(*iptState, string) {},
}

func parseIptablesRule(f []string) (rule, bool) {
	var s iptState
	for i := 0; i < len(f); i++ {
		name := f[i]
		if name == "--dports" {
			name = "--dport"
		} else if name == "--state" {
			name = "--ctstate"
		}
		if h, ok := iptOptions[name]; ok && i+1 < len(f) {
			i++
			h(&s, f[i])
		} else if name == "!" || strings.HasPrefix(name, "-") {
			s.ru.unclear = true
		}
	}
	switch s.target {
	case "ACCEPT":
		s.ru.accept = true
	case "DROP", "REJECT":
	case "RETURN", "LOG", "":
		return rule{}, false
	default:
		// A jump to another chain, such as the ones ufw adds.
		s.ru.unclear, s.ru.jump = true, s.target
	}
	if s.skip || strings.Contains(s.ru.proto, "icmp") {
		return rule{}, false
	}
	return s.ru, true
}
