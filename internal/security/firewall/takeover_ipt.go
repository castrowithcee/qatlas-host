package firewall

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// saveRule is one rule of iptables-save: its table, chain and the arguments after "-A <chain>". good is false when
// the line could not be split into arguments.
type saveRule struct {
	table, chain, text string
	args               []string
	good               bool
}

// saveData is the output of iptables-save: the default of each built-in chain by "table chain", and the rules.
type saveData struct {
	policies map[string]string
	rules    []saveRule
}

func readSave(text string) saveData {
	d := saveData{policies: map[string]string{}}
	table := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		f := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "*"):
			table = line[1:]
		case strings.HasPrefix(line, ":") && len(f) >= 2:
			d.policies[table+" "+f[0][1:]] = f[1]
		case len(f) >= 2 && f[0] == "-A":
			args, ok := splitSave(line)
			r := saveRule{table: table, chain: f[1], text: line, good: ok && len(args) >= 2}
			if r.good {
				r.args = args[2:]
			}
			d.rules = append(d.rules, r)
		}
	}
	return d
}

// splitSave splits a line of iptables-save into arguments: a value with spaces is in double quotes, and a quote or
// backslash in it has a backslash before it.
func splitSave(line string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	in, quoted, escaped := false, false, false
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case quoted && r == '\\':
			escaped = true
		case r == '"':
			quoted, in = !quoted, true
		case r == ' ' && !quoted:
			if in {
				out = append(out, cur.String())
				cur.Reset()
			}
			in = false
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, cur.String())
	}
	return out, !quoted && !escaped
}

// target is the chain or verdict a rule jumps to.
func (r saveRule) target() string {
	for i := 0; i+1 < len(r.args); i++ {
		if r.args[i] == "-j" || r.args[i] == "-g" {
			return r.args[i+1]
		}
	}
	return ""
}

// saveInput reads the chain INPUT of the filter table. The jumps of ufw are left out and those of the tools that
// ban addresses are left as they are; every other rule is one turning iptables off deletes.
func saveInput(d saveData, program string) ([]takeLine, []hostfirewall.Removal) {
	var lines []takeLine
	var remove []hostfirewall.Removal
	pos := 0
	for _, r := range d.rules {
		if r.table != "filter" || r.chain != "INPUT" {
			continue
		}
		pos++
		target := r.target()
		switch {
		case strings.HasPrefix(target, "ufw"):
			continue
		case keptTarget(target):
			lines = append(lines, takeLine{text: r.text, note: noteKept})
			continue
		case !r.good || target == "RETURN":
			lines = append(lines, takeLine{text: r.text, ok: true, ru: rule{unclear: true}})
		default:
			ru, ok := parseIptablesRule(r.args)
			lines = append(lines, takeLine{text: r.text, ru: ru, ok: ok})
		}
		remove = append(remove, hostfirewall.Removal{Program: program, Rule: r.args, Position: pos})
	}
	return lines, remove
}

// mapIptables takes over the chain INPUT of iptables and ip6tables. Every other rule must not exist, rules of Docker,
// ufw and the tools that ban addresses aside: qhost takes over incoming rules only.
func mapIptables(t *hostfirewall.Takeover, src hostfirewall.TakeoverSources) {
	var fams families
	for _, s := range []struct{ program, family, text string }{{"iptables", "ipv4", src.Iptables}, {"ip6tables", "ipv6", src.Ip6tables}} {
		if failed(src, s.program+"-save") {
			t.Problems = append(t.Problems, fmt.Sprintf("%s-save failed, so the %s rules could not be read", s.program, s.family))
			continue
		}
		d := readSave(s.text)
		policy := d.policies["filter INPUT"]
		if policy == "" {
			policy = "ACCEPT"
		}
		lines, remove := saveInput(d, s.program)
		rules, open := takeChain(s.program+" INPUT", s.family, policy == "ACCEPT", "-P INPUT "+policy, lines)
		t.Rules = append(t.Rules, rules...)
		t.Remove = append(t.Remove, remove...)
		fams.add(s.family, open)
		t.Problems = append(t.Problems, otherSaveRules(d, s.program)...)
	}
	for _, c := range nativeInputs(readNftChains(src.Nft)) {
		t.Problems = append(t.Problems, fmt.Sprintf("%s also checks incoming connections; qhost takes over one firewall at a time", c.place()))
	}
	fams.finish(t, "iptables")
}

// otherSaveRules names the rules that are not about incoming connections, and a default that blocks outgoing ones,
// which ufw would let out.
func otherSaveRules(d saveData, program string) []string {
	var out []string
	if p := d.policies["filter OUTPUT"]; p != "" && p != "ACCEPT" {
		out = append(out, fmt.Sprintf("the default of %s blocks outgoing connections (-P OUTPUT %s), and ufw lets them out", program, p))
	}
	for _, r := range d.rules {
		t := r.target()
		switch {
		case r.table == "filter" && r.chain == "INPUT", dockerLine(r.text), strings.HasPrefix(r.chain, "ufw"), strings.HasPrefix(t, "ufw"),
			keptTarget(r.chain), keptTarget(t):
			continue
		}
		out = append(out, fmt.Sprintf("%s %q (table %s) is not a rule for incoming connections; qhost takes over only those, "+
			"and turning %s off would drop it", program, r.text, r.table, program))
	}
	return out
}

// policiesOf are the defaults of the built-in chains of the filter tables that are not ACCEPT.
func policiesOf(src hostfirewall.TakeoverSources) []hostfirewall.Policy {
	var out []hostfirewall.Policy
	for _, s := range []struct{ program, text string }{{"iptables", src.Iptables}, {"ip6tables", src.Ip6tables}} {
		d := readSave(s.text)
		for _, chain := range []string{"INPUT", "FORWARD", "OUTPUT"} {
			if p := d.policies["filter "+chain]; p != "" && p != "ACCEPT" {
				out = append(out, hostfirewall.Policy{Program: s.program, Chain: chain, Target: p})
			}
		}
	}
	return out
}
