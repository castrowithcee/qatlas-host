package firewall

import (
	"context"
	"strings"
)

// nftRules reads the whole ruleset of nftables.
func nftRules(ctx context.Context, env Env) (*rulesets, error) {
	out, err := env.Run(ctx, "nft", "list", "ruleset")
	if err != nil {
		return nil, err
	}
	return parseNft(string(out)), nil
}

// filtersInput says whether the line with type, hook and policy is that of a chain that decides which packets reach
// the host. A chain of another type, such as nat, decides nothing about that.
func filtersInput(head string) bool {
	return strings.HasPrefix(head, "type filter ") && strings.Contains(head, " hook input ")
}

// parseNft reads the filter chains of the input hook. The tables of Docker are not the firewall of the host and are
// left out. A family with more than one such chain is not assessed: a packet must pass all of them, which this
// reading does not follow.
func parseNft(text string) *rulesets {
	v4, v6 := &ruleset{accept: true}, &ruleset{accept: true}
	counts := map[*ruleset]int{}
	chains := readNftChains(text)
	var fam, table string
	var cur []*ruleset
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		f := strings.Fields(line)
		switch {
		case len(f) == 4 && f[0] == "table":
			fam, table = f[1], f[2]
		case len(f) == 3 && f[0] == "chain", line == "}":
			cur = nil
		case filtersInput(line) && !strings.HasPrefix(table, "docker"):
			cur = familySets(fam, v4, v6)
			for _, rs := range cur {
				counts[rs]++
				rs.accept = !strings.Contains(line, "policy drop")
			}
		case cur != nil:
			addNftRule(cur, line, chains, fam+" "+table)
		}
	}
	for rs, n := range counts {
		if n > 1 {
			rs.rules = []rule{{unclear: true}}
		}
	}
	return &rulesets{v4, v6}
}

// addNftRule adds a rule line to the sets, unless it only jumps to a chain that does nothing.
func addNftRule(sets []*ruleset, line string, chains []nftChain, key string) {
	ru, ok := parseNftRule(line)
	if !ok || ru.jump != "" && !nftEffective(chains, key, ru.jump, map[string]bool{}) {
		return
	}
	for _, rs := range sets {
		rs.rules = append(rs.rules, ru)
	}
}

// nftEffective says whether a chain does something: a rule of its own, or a jump to a chain that does. A chain that is
// not listed counts as effective, as does any doubt. A cycle adds nothing by itself; path holds the chains being read.
func nftEffective(chains []nftChain, key, name string, path map[string]bool) bool {
	id := key + " " + name
	if path[id] {
		return false
	}
	path[id] = true
	defer delete(path, id)
	found := false
	for _, c := range chains {
		if c.key() != key || c.name != name {
			continue
		}
		found = true
		for _, l := range c.lines {
			if ru, ok := parseNftRule(l); ok && (ru.jump == "" || nftEffective(chains, key, ru.jump, path)) {
				return true
			}
		}
	}
	return !found
}

func familySets(fam string, v4, v6 *ruleset) []*ruleset {
	switch fam {
	case "ip":
		return []*ruleset{v4}
	case "ip6":
		return []*ruleset{v6}
	}
	return []*ruleset{v4, v6}
}

// nftScan is a rule line while its words are read. skip drops a rule that cannot let a new connection through.
type nftScan struct {
	f       []string
	i       int
	ru      rule
	verdict string
	skip    bool
}

// next returns the word after the current one, or "" at the end.
func (s *nftScan) next() string {
	if s.i < len(s.f) {
		s.i++
		return s.f[s.i-1]
	}
	return ""
}

// nftNoise are words that decide nothing about the ports.
var nftNoise = map[string]bool{"ip": true, "ip6": true, "meta": true, "counter": true, "limit": true, "rate": true,
	"burst": true, "packets": true, "bytes": true, "log": true}

// parseNftRule reads one rule line of an input chain, as far as the words below go; another word makes it unclear.
func parseNftRule(line string) (rule, bool) {
	if i := strings.Index(line, " comment "); i >= 0 {
		line = line[:i]
	}
	// 'reject with <answer>' blocks either way; the words of the answer decide nothing.
	if i := strings.Index(line, "reject with "); i >= 0 {
		line = line[:i] + "reject"
	}
	s := &nftScan{f: strings.Fields(strings.NewReplacer("{", " ", "}", " ").Replace(line))}
	for s.i < len(s.f) {
		s.step(s.next())
	}
	if s.skip || s.verdict == "" {
		return rule{}, false
	}
	s.ru.accept = s.verdict == "accept"
	return s.ru, true
}

func (s *nftScan) step(w string) {
	switch w {
	case "tcp", "udp":
		s.ru.proto = w
	case "dport":
		s.dport()
	case "saddr":
		s.ru.scoped = s.ru.scoped || !anySource(s.next())
	case "iif", "iifname":
		s.skip = s.skip || strings.Trim(s.next(), `"`) == "lo"
		s.ru.scoped = true
	case "ct":
		s.ctState()
	case "l4proto", "protocol", "nexthdr":
		s.l4proto()
	case "icmp", "icmpv6":
		s.skip = true
	case "accept", "drop", "reject":
		s.verdict = w
	case "jump", "goto":
		s.verdict, s.ru.unclear = w, true
		s.ru.jump = s.next()
	default:
		if !nftNoise[w] && !isPortWord(w) && !strings.Contains(w, "/") {
			s.ru.unclear = true
		}
	}
}

func (s *nftScan) dport() {
	var ports []string
	for s.i < len(s.f) && isPortWord(strings.TrimSuffix(s.f[s.i], ",")) {
		ports = append(ports, strings.TrimSuffix(s.next(), ","))
	}
	var ok bool
	if s.ru.ports, ok = parsePorts(strings.Join(ports, ",")); !ok {
		s.ru.unclear = true
	}
}

// ctState reads 'ct state <states>'; a set may span several words, each but the last ending in a comma.
func (s *nftScan) ctState() {
	if s.next() != "state" {
		s.ru.unclear = true
		return
	}
	states := s.next()
	for strings.HasSuffix(states, ",") && s.i < len(s.f) {
		states += s.next()
	}
	s.skip = s.skip || !strings.Contains(states, "new")
}

func (s *nftScan) l4proto() {
	switch w := s.next(); {
	case w == "tcp" || w == "udp":
		s.ru.proto = w
	case strings.Contains(w, "icmp"):
		s.skip = true
	default:
		s.ru.unclear = true
	}
}

func isPortWord(s string) bool {
	_, ok := parsePorts(s)
	return ok
}
