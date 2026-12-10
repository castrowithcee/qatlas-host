package hostfirewall

import (
	"context"
	"fmt"
	"strings"
)

// The firewalls whose rules qhost can take over into ufw, as the kind of the firewall report names them.
const (
	TakeoverNftables = "nftables"
	TakeoverIptables = "iptables"
	TakeoverPlesk    = "plesk"
)

// Takeover is the plan to take the firewall that leads the host over into ufw: every rule of that firewall next to
// what qhost makes of it, and the ufw rules that result. It is Ready only when no rule is unclear and no problem is
// named, because qhost never guesses what a rule means.
type Takeover struct {
	// Kind is the firewall taken over: TakeoverNftables, TakeoverIptables or TakeoverPlesk.
	Kind  string         `json:"kind"`
	Rules []TakeoverRule `json:"rules"`
	// Problems are reasons against the takeover that belong to no single rule, in English.
	Problems []string `json:"problems,omitempty"`
	// Allows are the ufw rules that let the same ports in, each for every sender over IPv4 and IPv6.
	Allows []Allow `json:"allows"`
	// Remove is what turning the other firewall off deletes, with what puts it back.
	Remove []Removal `json:"-"`
	// Policies are the default rules of the kernel firewall that are not ACCEPT; turning ufw off sets them to ACCEPT.
	Policies []Policy `json:"-"`
	// Sources are the outputs the rules were read from, kept for the journal.
	Sources TakeoverSources `json:"-"`
}

// TakeoverRule is one rule of the other firewall next to what the takeover makes of it: the ufw rules that let the
// same in, a note why none is needed, or why the rule cannot be taken over.
type TakeoverRule struct {
	// Family is ipv4, ipv6 or both.
	Family string `json:"family"`
	// Place names the chain, such as "nftables inet filter input" or "iptables INPUT".
	Place string `json:"place"`
	// Existing is the rule as the firewall lists it.
	Existing string `json:"existing"`
	// UFW are the ufw rules it becomes, such as "allow 22/tcp".
	UFW     []string `json:"ufw,omitempty"`
	Note    string   `json:"note,omitempty"`
	Unclear string   `json:"unclear,omitempty"`
	// Code names the Note or Unclear text, one of TakeoverCodes, so that an interface can show it in its own language.
	Code string `json:"code,omitempty"`
}

// TakeoverCodes are the fixed codes of the notes and reasons of a rule; the text stays English in the report.
var TakeoverCodes = []string{"unread", "scoped", "all-ports", "limit", "shadow", "open", "blocked", "closed", "policy", "kept",
	"skip-lo", "skip-established", "skip-invalid", "skip-icmp", "skip-other"}

// Allow is one port or range of ports of one protocol that ufw lets in for everyone.
type Allow struct {
	Protocol string `json:"protocol"`
	Low      int    `json:"low"`
	High     int    `json:"high"`
}

// String is the form ufw takes: 22/tcp or 6000:6010/udp.
func (a Allow) String() string {
	if a.High != a.Low {
		return fmt.Sprintf("%d:%d/%s", a.Low, a.High, a.Protocol)
	}
	return fmt.Sprintf("%d/%s", a.Low, a.Protocol)
}

// Covers says whether the allow lets port in over proto.
func (a Allow) Covers(proto string, port int) bool {
	return a.Protocol == proto && port >= a.Low && port <= a.High
}

// ParseAllow reads the form of String and nothing else.
func ParseAllow(s string) (Allow, bool) {
	spec, proto, ok := strings.Cut(s, "/")
	if !ok || (proto != "tcp" && proto != "udp") {
		return Allow{}, false
	}
	lo, hi, ok := parsePortSpec(spec)
	a := Allow{Protocol: proto, Low: lo, High: hi}
	return a, ok && a.String() == s
}

// Removal is one part of the other firewall that turning it off deletes. Program is nft, iptables or ip6tables.
type Removal struct {
	Program string `json:"program"`
	// Family, Table and Chain name a chain of nftables; Restore is the nft script that puts it back as it was.
	Family  string `json:"family,omitempty"`
	Table   string `json:"table,omitempty"`
	Chain   string `json:"chain,omitempty"`
	Restore string `json:"restore,omitempty"`
	// Rule is a rule of the chain INPUT of iptables as iptables-save writes it after "-A INPUT", one argument
	// each, and Position its place in the chain, from 1.
	Rule     []string `json:"rule,omitempty"`
	Position int      `json:"position,omitempty"`
}

// Same says whether r names the same chain or rule as o.
func (r Removal) Same(o Removal) bool {
	return r.Program == o.Program && r.Family == o.Family && r.Table == o.Table && r.Chain == o.Chain &&
		strings.Join(r.Rule, "\x00") == strings.Join(o.Rule, "\x00")
}

// Policy is the default rule of a built-in chain of the filter table, as "iptables -P <Chain> <Target>" sets it.
type Policy struct {
	Program string `json:"program"`
	Chain   string `json:"chain"`
	Target  string `json:"target"`
}

// TakeoverSources are the outputs of iptables-save, ip6tables-save and nft list ruleset; Failed names the programs
// that failed, whose output is empty.
type TakeoverSources struct {
	Iptables  string   `json:"iptables_save"`
	Ip6tables string   `json:"ip6tables_save"`
	Nft       string   `json:"nft_ruleset"`
	Failed    []string `json:"failed,omitempty"`
}

// ReadTakeover reads, as root, the rules of the firewall of a kind, or of the one that leads the host when kind is
// empty, and maps them to ufw. Package firewall, which reads rules and which the host changes cannot import, sets it;
// while it is nil there is no takeover.
var ReadTakeover func(ctx context.Context, env Env, kind string) Takeover

// Ready says whether the takeover can go ahead without guessing.
func (t Takeover) Ready() bool { return len(t.Blockers()) == 0 }

// Blockers names every unclear rule with its reason, and every problem.
func (t Takeover) Blockers() []string {
	var out []string
	for _, r := range t.Rules {
		if r.Unclear != "" {
			out = append(out, fmt.Sprintf("%s %q: %s", r.Place, r.Existing, r.Unclear))
		}
	}
	return append(out, t.Problems...)
}

// TakeoverPanelWord is the argument by which a person confirms that a panel such as Plesk no longer leads the
// firewall after the takeover.
const TakeoverPanelWord = "panel-stops-leading"

// SetupArgs are the arguments of the host change that sets up ufw for this takeover.
func (t Takeover) SetupArgs() []string {
	args := []string{t.Kind}
	if t.Kind == TakeoverPlesk {
		args = append(args, TakeoverPanelWord)
	}
	for _, a := range t.Allows {
		args = append(args, a.String())
	}
	return args
}

// TakeoverComment is the comment of every ufw rule a takeover adds.
func TakeoverComment(kind string) string {
	if kind == TakeoverPlesk {
		return "taken over from Plesk"
	}
	return "taken over from " + kind
}

// FormatAllows lists allows for a sentence.
func FormatAllows(allows []Allow) string {
	parts := make([]string, len(allows))
	for i, a := range allows {
		parts[i] = a.String()
	}
	return strings.Join(parts, ", ")
}
