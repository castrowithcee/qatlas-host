package firewall

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// ufwRules reads 'ufw status verbose'. ufw leads iptables or nftables below it, so the report of ufw itself is the
// one place that holds its rules in one list.
func ufwRules(ctx context.Context, env Env) (*rulesets, error) {
	out, err := env.Run(ctx, "ufw", "status", "verbose")
	if err != nil {
		return nil, fmt.Errorf("ufw status: %w", err)
	}
	return parseUFW(string(out)), nil
}

var (
	ufwRuleLine = regexp.MustCompile(`^(\S.*?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)(?: (IN|OUT|FWD))?\s{2,}(\S.*)$`)
	ufwDefault  = regexp.MustCompile(`(\w+) \(incoming\)`)
	// ufwComment is the comment ufw prints at the end of a rule, free text that would otherwise read as part of the sender.
	ufwComment = regexp.MustCompile(`\s+# .*$`)
)

func parseUFW(text string) *rulesets {
	v4, v6 := &ruleset{}, &ruleset{}
	inRules := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \r")
		switch {
		case strings.HasPrefix(line, "Status: inactive"):
			v4.accept, v6.accept = true, true
			return &rulesets{v4, v6}
		case strings.HasPrefix(line, "Default:"):
			if m := ufwDefault.FindStringSubmatch(line); m != nil {
				v4.accept = m[1] == "allow"
				v6.accept = v4.accept
			}
		case strings.HasPrefix(line, "--"):
			inRules = true
		case inRules:
			if ru, isV6, ok := parseUFWRule(line); ok {
				if isV6 {
					v6.rules = append(v6.rules, ru)
				} else {
					v4.rules = append(v4.rules, ru)
				}
			}
		}
	}
	return &rulesets{v4, v6}
}

// parseUFWRule reads one line of the rule list. Rules for outgoing or forwarded traffic are skipped.
func parseUFWRule(line string) (ru rule, isV6, ok bool) {
	m := ufwRuleLine.FindStringSubmatch(ufwComment.ReplaceAllString(line, ""))
	if m == nil || m[3] == "OUT" || m[3] == "FWD" {
		return rule{}, false, false
	}
	to, from := m[1], m[4]
	isV6 = strings.Contains(to, "(v6)") || strings.Contains(from, "(v6)")
	to = strings.TrimSpace(strings.ReplaceAll(to, "(v6)", ""))
	from = strings.TrimSpace(strings.ReplaceAll(from, "(v6)", ""))
	ru = rule{accept: m[2] == "ALLOW" || m[2] == "LIMIT", scoped: !anySource(from)}
	if to == "Anywhere" {
		return ru, isV6, true
	}
	spec, proto, _ := strings.Cut(to, "/")
	ports, good := parsePorts(spec)
	if !good || strings.Contains(to, " ") || (proto != "" && proto != "tcp" && proto != "udp") {
		// An application profile, an interface or another protocol: it names ports qhost cannot read here.
		ru.unclear = true
		return ru, isV6, true
	}
	ru.ports, ru.proto = ports, proto
	return ru, isV6, true
}
