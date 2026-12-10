package firewall

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// The host changes cannot import this package, so they read a takeover through hostfirewall.ReadTakeover.
func init() { hostfirewall.ReadTakeover = ReadTakeover }

// ReadTakeover reads, as root, the rules of the firewall of a kind, or of the one that leads the host when kind is
// empty, and maps the rules for incoming connections to ufw. It changes nothing. Rules made with iptables through
// its nftables backend are taken over as iptables.
func ReadTakeover(ctx context.Context, env Env, kind string) hostfirewall.Takeover {
	src := readSources(ctx, env)
	k := Kind(kind)
	if k == "" {
		if k = detect(ctx, env).kind; k == KindNftables && madeWithIptables(src.Nft) {
			k = KindIptables
		}
	}
	return mapTakeover(k, src)
}

// TakeoverFor reads the takeover of the firewall that r reports, as root; ok is false where there is none to show: the
// rules were not read, or the firewall is not one qhost takes over.
func TakeoverFor(ctx context.Context, env Env, r Report) (hostfirewall.Takeover, bool) {
	if r.Rules != RulesRead || (r.Kind != KindNftables && r.Kind != KindIptables && r.Kind != KindPlesk) {
		return hostfirewall.Takeover{}, false
	}
	return ReadTakeover(ctx, env, ""), true
}

func readSources(ctx context.Context, env Env) hostfirewall.TakeoverSources {
	var src hostfirewall.TakeoverSources
	for _, s := range []struct {
		out  *string
		argv []string
	}{{&src.Iptables, []string{"iptables-save"}}, {&src.Ip6tables, []string{"ip6tables-save"}}, {&src.Nft, []string{"nft", "list", "ruleset"}}} {
		out, err := env.Run(ctx, s.argv[0], s.argv[1:]...)
		if err != nil {
			src.Failed = append(src.Failed, s.argv[0])
			continue
		}
		*s.out = string(out)
	}
	return src
}

// mapTakeover maps the rules of a firewall of kind to ufw, from the outputs in src.
func mapTakeover(kind Kind, src hostfirewall.TakeoverSources) hostfirewall.Takeover {
	t := hostfirewall.Takeover{Kind: string(kind), Rules: []hostfirewall.TakeoverRule{}, Allows: []hostfirewall.Allow{}, Sources: src}
	t.Policies = policiesOf(src)
	switch kind {
	case KindNftables:
		mapNft(&t, src)
	case KindIptables, KindPlesk:
		mapIptables(&t, src)
	case KindUFW:
		t.Problems = []string{"ufw leads the firewall already, so there is nothing to take over"}
	case KindFirewalld:
		t.Problems = []string{"qhost does not take over firewalld"}
	case KindNone:
		t.Problems = []string{"no firewall leads this host, so there is nothing to take over"}
	default:
		t.Problems = []string{fmt.Sprintf("qhost cannot take over a firewall of the kind %q", kind)}
	}
	return t
}

// takeLine is one rule of an input chain as the takeover reads it. ok false is a rule that decides nothing about a
// new connection to a port; note, when set, says why the rule is left as it is.
type takeLine struct {
	text  string
	ru    rule
	ok    bool
	limit bool
	note  string
}

// The reasons a rule cannot be taken over, and the notes on rules that need no ufw rule.
const (
	reasonUnread   = "qhost cannot read this rule to the end, such as a jump to another chain or a match it does not know"
	reasonScoped   = "it holds for some senders or network interfaces only; qhost takes over rules for everyone only"
	reasonAllPorts = "it lets in every port of a protocol, or more than tcp and udp; qhost takes over rules for named tcp and udp ports only"
	reasonLimit    = "it lets connections in at a limited rate only, which the ufw rules of qhost do not do"
	reasonShadow   = "a rule before it blocks some of the same ports, which ufw rules for everyone cannot follow"
	reasonOpen     = "the default lets in every port that no rule blocks; ufw lets in only the ports of its rules"
	noteBlocked    = "not needed: ufw blocks this by default, as no ufw rule lets it in"
	noteClosed     = "not needed: it blocks everything no rule before it let in, which ufw does by default"
	notePolicy     = "not needed: ufw blocks incoming connections by default too"
	noteKept       = "left as it is: it belongs to fail2ban or CrowdSec, which work next to ufw"

	noteSkipLo      = "not needed: traffic of the host to itself, which ufw lets through itself"
	noteSkipState   = "not needed: answers to connections already open, which ufw lets through itself"
	noteSkipInvalid = "not needed: ufw drops broken packets itself"
	noteSkipICMP    = "not needed: ICMP such as ping, whose needed kinds ufw lets through itself"
	noteSkipOther   = "not needed: it decides nothing about new connections to a port"
)

// takeCodes give the text of every reason and note its code in hostfirewall.TakeoverCodes.
var takeCodes = map[string]string{reasonUnread: "unread", reasonScoped: "scoped", reasonAllPorts: "all-ports", reasonLimit: "limit",
	reasonShadow: "shadow", reasonOpen: "open", noteBlocked: "blocked", noteClosed: "closed", notePolicy: "policy", noteKept: "kept",
	noteSkipLo: "skip-lo", noteSkipState: "skip-established", noteSkipInvalid: "skip-invalid", noteSkipICMP: "skip-icmp", noteSkipOther: "skip-other"}

// coded sets the code of the text a rule carries.
func coded(r hostfirewall.TakeoverRule) hostfirewall.TakeoverRule {
	r.Code = takeCodes[r.Note+r.Unclear]
	return r
}

// takeChain reads the rules of one input chain in order, the first that matches deciding, and returns them next to
// their ufw rules with the ports the chain lets in for everyone.
func takeChain(place, family string, accept bool, policy string, lines []takeLine) ([]hostfirewall.TakeoverRule, *portSet) {
	open := &portSet{}
	var out []hostfirewall.TakeoverRule
	var blocks []rule
	closed := false
	for _, l := range lines {
		tr := hostfirewall.TakeoverRule{Family: family, Place: place, Existing: l.text}
		switch {
		case l.note != "":
			tr.Note = l.note
		case !l.ok:
			tr.Note = skipNote(l.text)
		case l.ru.unclear:
			tr.Unclear = reasonUnread
		case l.limit:
			tr.Unclear = reasonLimit
		case !l.ru.accept:
			blocks = append(blocks, l.ru)
			tr.Note = noteBlocked
			if !l.ru.scoped && l.ru.proto == "" && len(l.ru.ports) == 0 {
				tr.Note, closed = noteClosed, true
			}
		default:
			tr.UFW, tr.Unclear = takeAccept(l.ru, blocks, open)
		}
		out = append(out, coded(tr))
	}
	tr := hostfirewall.TakeoverRule{Family: family, Place: place, Existing: policy, Note: notePolicy}
	if accept && !closed {
		tr.Note, tr.Unclear = "", reasonOpen
	}
	return append(out, coded(tr)), open
}

// takeAccept maps a rule that lets in, or says why it cannot.
func takeAccept(ru rule, blocks []rule, open *portSet) ([]string, string) {
	switch {
	case ru.scoped:
		return nil, reasonScoped
	case ru.proto != "tcp" && ru.proto != "udp" || len(ru.ports) == 0:
		return nil, reasonAllPorts
	case slices.ContainsFunc(blocks, func(b rule) bool { return overlaps(b, ru) }):
		return nil, reasonShadow
	}
	var ufw []string
	for _, p := range ru.ports {
		if p.lo < 1 || p.hi > 65535 || p.lo > p.hi {
			return nil, reasonUnread
		}
		open.add(ru.proto, p)
		ufw = append(ufw, "allow "+hostfirewall.Allow{Protocol: ru.proto, Low: p.lo, High: p.hi}.String())
	}
	return ufw, ""
}

func overlaps(a, b rule) bool {
	if a.proto != "" && b.proto != "" && a.proto != b.proto {
		return false
	}
	if len(a.ports) == 0 || len(b.ports) == 0 {
		return true
	}
	for _, p := range a.ports {
		for _, q := range b.ports {
			if p.lo <= q.hi && q.lo <= p.hi {
				return true
			}
		}
	}
	return false
}

func skipNote(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, `"lo"`) || strings.Contains(low, "-i lo "):
		return noteSkipLo
	case strings.Contains(low, "established") || strings.Contains(low, "related"):
		return noteSkipState
	case strings.Contains(low, "invalid"):
		return noteSkipInvalid
	case strings.Contains(low, "icmp"):
		return noteSkipICMP
	}
	return noteSkipOther
}

// portSet holds the tcp and udp ports that are let in.
type portSet struct{ tcp, udp [65536]bool }

func (s *portSet) of(proto string) *[65536]bool {
	if proto == "udp" {
		return &s.udp
	}
	return &s.tcp
}

func (s *portSet) add(proto string, p portRange) {
	a := s.of(proto)
	for n := p.lo; n <= p.hi; n++ {
		a[n] = true
	}
}

// allows lists the set as ufw rules, ranges where ports follow one another, by port and then protocol.
func (s *portSet) allows() []hostfirewall.Allow {
	out := []hostfirewall.Allow{}
	for _, proto := range []string{"tcp", "udp"} {
		a := s.of(proto)
		for n := 1; n <= 65535; n++ {
			if !a[n] {
				continue
			}
			lo := n
			for n < 65535 && a[n+1] {
				n++
			}
			out = append(out, hostfirewall.Allow{Protocol: proto, Low: lo, High: n})
		}
	}
	slices.SortStableFunc(out, func(x, y hostfirewall.Allow) int { return x.Low - y.Low })
	return out
}

// families gathers the ports each address family lets in. A packet must pass every input chain of its family, so
// a family with several chains lets in what all of them let in.
type families struct{ v4, v6 *portSet }

func (f *families) add(family string, s *portSet) {
	if family != "ipv6" {
		f.v4 = intersect(f.v4, s)
	}
	if family != "ipv4" {
		f.v6 = intersect(f.v6, s)
	}
}

func intersect(a, b *portSet) *portSet {
	if a == nil {
		c := *b
		return &c
	}
	for i := range a.tcp {
		a.tcp[i] = a.tcp[i] && b.tcp[i]
		a.udp[i] = a.udp[i] && b.udp[i]
	}
	return a
}

// finish sets the allows when both families let in the same ports, since a ufw rule of qhost holds for both.
func (f families) finish(t *hostfirewall.Takeover, name string) {
	for _, fam := range []struct {
		label string
		set   *portSet
	}{{"IPv4", f.v4}, {"IPv6", f.v6}} {
		if fam.set == nil {
			t.Problems = append(t.Problems, fmt.Sprintf("no rule of %s checks incoming connections over %s, so every port is open there; "+
				"ufw would close every port it has no rule for", name, fam.label))
		}
	}
	if f.v4 == nil || f.v6 == nil {
		return
	}
	a4, a6 := f.v4.allows(), f.v6.allows()
	if !slices.Equal(a4, a6) {
		t.Problems = append(t.Problems, fmt.Sprintf("IPv4 and IPv6 let in different ports (IPv4: %s; IPv6: %s), and a ufw rule of qhost holds for both",
			orNone(a4), orNone(a6)))
		return
	}
	t.Allows = a4
}

func orNone(a []hostfirewall.Allow) string {
	if len(a) == 0 {
		return "none"
	}
	return hostfirewall.FormatAllows(a)
}

// keptTarget is a chain of a tool that bans addresses next to any firewall; qhost leaves its rules as they are.
func keptTarget(name string) bool {
	return strings.HasPrefix(name, "f2b-") || strings.HasPrefix(name, "crowdsec")
}

// dockerLine is a rule of Docker, which the firewall for containers handles apart.
func dockerLine(text string) bool {
	return strings.Contains(strings.ToLower(text), "docker") || strings.Contains(text, "br-")
}

func hasWord(text, word string) bool { return slices.Contains(strings.Fields(text), word) }
