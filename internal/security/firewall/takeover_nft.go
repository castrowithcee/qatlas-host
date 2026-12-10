package firewall

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// nftChain is one chain of 'nft list ruleset': hook is empty for a chain that only jumps lead to, head is its line
// with type, hook and policy, and lines are its rules.
type nftChain struct {
	family, table, name, hook string
	accept                    bool
	head                      string
	lines                     []string
}

func (c nftChain) key() string   { return c.family + " " + c.table }
func (c nftChain) place() string { return "nftables " + c.family + " " + c.table + " " + c.name }

// significant says whether the chain does anything beyond letting everything through, rules of Docker aside.
func (c nftChain) significant() bool {
	if !c.accept {
		return true
	}
	for _, l := range c.lines {
		if !dockerLine(l) {
			return true
		}
	}
	return false
}

// setHead reads the line with type, hook and policy.
func (c *nftChain) setHead(line string) {
	c.head, c.accept = line, !strings.Contains(line, "policy drop")
	if i := strings.Index(line, " hook "); i >= 0 {
		c.hook = strings.Fields(line[i+6:])[0]
	}
}

// readNftChains reads the chains of every table. It counts braces outside quotes, so sets and maps whose elements
// span lines are passed over.
func readNftChains(text string) []nftChain {
	var r nftReader
	for _, raw := range strings.Split(text, "\n") {
		if line := strings.TrimSpace(raw); line != "" && !strings.HasPrefix(line, "#") {
			r.line(line)
		}
	}
	return r.out
}

// nftReader is the state of readNftChains: the table it is in, the chain it reads and how deep the braces go.
type nftReader struct {
	out        []nftChain
	fam, table string
	cur        *nftChain
	depth      int
}

func (r *nftReader) line(line string) {
	f := strings.Fields(line)
	switch {
	case r.depth == 0 && len(f) >= 3 && f[0] == "table":
		r.fam, r.table = f[1], f[2]
	case r.depth == 1 && len(f) >= 2 && f[0] == "chain":
		r.cur = &nftChain{family: r.fam, table: r.table, name: f[1], accept: true}
	case r.depth == 2 && r.cur != nil && strings.HasPrefix(line, "type "):
		r.cur.setHead(line)
	case r.depth == 2 && r.cur != nil && line != "}":
		r.cur.lines = append(r.cur.lines, line)
	}
	r.depth += braces(line)
	if r.cur != nil && r.depth < 2 {
		r.out = append(r.out, *r.cur)
		r.cur = nil
	}
}

// braces is the number of opening minus closing braces outside double quotes.
func braces(line string) int {
	n, quoted := 0, false
	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '{':
			n++
		case r == '}':
			n--
		}
	}
	return n
}

// ignoredTable belongs to Docker or to a tool that bans addresses next to any firewall.
func ignoredTable(name string) bool {
	return strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "f2b") || strings.HasPrefix(name, "crowdsec")
}

// iptablesTables are the tables that iptables makes through its nftables backend: ip or ip6 tables of iptables'
// names with a chain of iptables' built-in names. Their rules are those of iptables, also ufw's.
func iptablesTables(chains []nftChain) map[string]bool {
	out := map[string]bool{}
	for _, c := range chains {
		builtin := strings.Contains(" INPUT FORWARD OUTPUT PREROUTING POSTROUTING ", " "+c.name+" ")
		named := strings.Contains(" filter nat mangle raw security ", " "+c.table+" ")
		if (c.family == "ip" || c.family == "ip6") && named && builtin {
			out[c.key()] = true
		}
	}
	return out
}

// madeWithIptables says that the input rules of nftables were all made with iptables.
func madeWithIptables(text string) bool {
	chains := readNftChains(text)
	return len(nativeInputs(chains)) == 0 && len(iptablesInputs(chains)) > 0
}

// nativeInputs are the input chains of nftables itself that do something.
func nativeInputs(chains []nftChain) []nftChain {
	ipt := iptablesTables(chains)
	var out []nftChain
	for _, c := range chains {
		if c.hook == "input" && !ignoredTable(c.table) && !ipt[c.key()] && c.significant() {
			out = append(out, c)
		}
	}
	return out
}

// iptablesInputs are the chains INPUT made with iptables that hold rules other than those of ufw and of the tools
// that ban addresses.
func iptablesInputs(chains []nftChain) []nftChain {
	ipt := iptablesTables(chains)
	var out []nftChain
	for _, c := range chains {
		if !ipt[c.key()] || c.name != "INPUT" {
			continue
		}
		for _, l := range c.lines {
			if !strings.Contains(l, "ufw") && !strings.Contains(l, "f2b-") && !strings.Contains(l, "crowdsec") {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

var nftName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// mapNft takes over the input chains of nftables itself. Every other chain that does something in a table of
// nftables must not exist: turning nftables off drops its configuration, and qhost takes over incoming rules only.
func mapNft(t *hostfirewall.Takeover, src hostfirewall.TakeoverSources) {
	if failed(src, "nft") {
		t.Problems = append(t.Problems, "nft list ruleset failed, so the rules of nftables could not be read")
		return
	}
	chains := readNftChains(src.Nft)
	var fams families
	taken := map[string]bool{}
	for _, c := range nativeInputs(chains) {
		if !nftName.MatchString(c.table) || !nftName.MatchString(c.name) || (c.family != "ip" && c.family != "ip6" && c.family != "inet") {
			t.Problems = append(t.Problems, fmt.Sprintf("qhost cannot take over %s: only chains of the families ip, ip6 and inet with plain names", c.place()))
			continue
		}
		rules, open := takeChain(c.place(), nftFamily(c.family), c.accept, c.head, nftLines(c.lines))
		t.Rules = append(t.Rules, rules...)
		fams.add(nftFamily(c.family), open)
		taken[c.place()] = true
		t.Remove = append(t.Remove, hostfirewall.Removal{Program: "nft", Family: c.family, Table: c.table, Chain: c.name, Restore: nftRestore(c)})
	}
	ipt := iptablesTables(chains)
	for _, c := range chains {
		if !taken[c.place()] && !ignoredTable(c.table) && !ipt[c.key()] && c.significant() {
			t.Problems = append(t.Problems, fmt.Sprintf("%s does more than let incoming connections in or block them; "+
				"qhost takes over only that, and turning nftables off would drop the rest", c.place()))
		}
	}
	for _, c := range iptablesInputs(chains) {
		t.Problems = append(t.Problems, fmt.Sprintf("%s holds rules made with iptables; take the firewall over as iptables", c.place()))
	}
	legacyInput(t, src, ipt)
	fams.finish(t, "nftables")
}

// legacyInput names rules for incoming connections that iptables holds without nftables seeing them.
func legacyInput(t *hostfirewall.Takeover, src hostfirewall.TakeoverSources, ipt map[string]bool) {
	for _, s := range []struct{ program, text, table string }{{"iptables", src.Iptables, "ip filter"}, {"ip6tables", src.Ip6tables, "ip6 filter"}} {
		if ipt[s.table] {
			continue
		}
		if _, remove := saveInput(readSave(s.text), s.program); len(remove) > 0 {
			t.Problems = append(t.Problems, fmt.Sprintf("%s also checks incoming connections in its chain INPUT; qhost takes over one firewall at a time", s.program))
		}
	}
}

func nftFamily(f string) string {
	switch f {
	case "ip":
		return "ipv4"
	case "ip6":
		return "ipv6"
	}
	return "both"
}

func nftLines(lines []string) []takeLine {
	out := make([]takeLine, len(lines))
	for i, l := range lines {
		ru, ok := parseNftRule(l)
		out[i] = takeLine{text: l, ru: ru, ok: ok, limit: hasWord(l, "limit")}
	}
	return out
}

// nftRestore is the script for nft -f that puts the chain back as it was, also over a chain that is still there.
func nftRestore(c nftChain) string {
	var b strings.Builder
	fmt.Fprintf(&b, "add table %s %s\n", c.family, c.table)
	fmt.Fprintf(&b, "add chain %s %s %s { %s }\n", c.family, c.table, c.name, c.head)
	fmt.Fprintf(&b, "flush chain %s %s %s\n", c.family, c.table, c.name)
	fmt.Fprintf(&b, "table %s %s {\n\tchain %s {\n\t\t%s\n", c.family, c.table, c.name, c.head)
	for _, l := range c.lines {
		fmt.Fprintf(&b, "\t\t%s\n", l)
	}
	b.WriteString("\t}\n}\n")
	return b.String()
}

func failed(src hostfirewall.TakeoverSources, program string) bool {
	for _, f := range src.Failed {
		if f == program {
			return true
		}
	}
	return false
}
