package hostrestore

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// CheckFirewall says what this server does with each opening of the old one, as hostchange.CheckRestoreFirewall does.
type CheckFirewall func(ctx context.Context, sshThere []int, openings []hostchange.OldOpening) ([]hostchange.RestoreCheck, error)

// maxOldPorts bounds the ports in the rules of the old server, which are foreign; a real firewall is far below it.
const maxOldPorts = 2000

// ErrTooManyRules marks rules that no real firewall has.
var ErrTooManyRules = errors.New("the firewall of the old server names more ports than this step reads")

// Firewall are the entries of the firewall step: every port the old server let everyone in on, whatever tool led its
// firewall, and after them each rule that is no such opening, with the reason. The rules come from the description, those
// of ufw from its own files, which also write out the ports of application profiles.
func Firewall(ctx context.Context, desc hostdescription.Description, old hostchange.OldFirewall, check CheckFirewall) ([]Entry, error) {
	fw := desc.Network.Firewall
	switch {
	case fw == nil || fw.Rules == nil && fw.Tool != string(firewall.KindNone):
		return Checks(leftRule(nil, "", "the rules of the old firewall could not be read when the backup was made")), nil
	case fw.Tool == string(firewall.KindNone):
		return Checks(leftRule(nil, "", "the old server had no firewall that Qatlas Host knows")), nil
	}
	list := *fw.Rules
	if fw.Tool == string(firewall.KindUFW) && old.UFW {
		list = ufwList(list, old)
	}
	openings, left, err := openingsOf(list)
	if err != nil {
		return nil, err
	}
	var found []hostchange.RestoreCheck
	if len(openings) > 0 {
		there := desc.Access.SSHPorts
		if len(there) == 0 {
			there = []int{22}
		}
		if found, err = check(ctx, there, openings); err != nil {
			return nil, err
		}
	}
	return Checks(append(found, left...)), nil
}

// ufwList replaces the rules of the description by those of the files of ufw and keeps its defaults.
func ufwList(list firewall.RuleList, old hostchange.OldFirewall) firewall.RuleList {
	family := func(f *firewall.FamilyRules, tuples []hostfirewall.UFWTuple) *firewall.FamilyRules {
		if f == nil {
			return nil
		}
		out := &firewall.FamilyRules{Default: f.Default}
		for _, t := range tuples {
			r := firewall.Rule{Action: firewall.ActionBlock, Protocol: t.Protocol, Limited: !t.Everyone || t.Action == "limit", Unclear: t.Unread}
			if t.Opens() {
				r.Action = firewall.ActionAllow
			}
			for _, a := range t.Ports {
				a.Protocol = "tcp" // only for its form
				r.Ports = append(r.Ports, strings.TrimSuffix(a.FirewalldSpec(), "/tcp"))
			}
			out.Rules = append(out.Rules, r)
		}
		return out
	}
	return firewall.RuleList{IPv4: family(list.IPv4, old.UFW4), IPv6: family(list.IPv6, old.UFW6)}
}

// oldRule is a rule of the old firewall whose foreign words are checked. ports are its ports, once for each protocol it
// holds for; one that decides for something else has none and other set.
type oldRule struct {
	firewall.Rule
	ports []hostfirewall.Allow
	other bool
}

type oldFamily struct {
	open  bool
	rules []oldRule
}

// verdicts of a family about a port.
type verdict int

const (
	unread verdict = iota
	open
	blocked
	unsure
)

func readFamily(f *firewall.FamilyRules) *oldFamily {
	// A family without a rule was not led, as with ufw that leaves IPv6 alone.
	if f == nil || len(f.Rules) == 0 {
		return nil
	}
	out := &oldFamily{open: f.Default == firewall.ActionAllow}
	for _, r := range f.Rules {
		out.rules = append(out.rules, readRule(r))
	}
	return out
}

func readRule(r firewall.Rule) oldRule {
	o := oldRule{Rule: r}
	if r.Action != firewall.ActionAllow && r.Action != firewall.ActionBlock {
		o.Action, o.Unclear = firewall.ActionBlock, true
	}
	protocols := []string{r.Protocol}
	switch r.Protocol {
	case "":
		protocols = []string{"tcp", "udp"}
	case "tcp", "udp":
	default:
		o.other = true
		return o
	}
	specs := r.Ports
	if len(specs) == 0 {
		specs = []string{"1-65535"}
	}
	for _, s := range specs {
		for _, p := range protocols {
			a, ok := hostfirewall.ParseFirewalldSpec(s + "/" + p)
			if !ok {
				o.Unclear, o.ports = true, everyPort()
				return o
			}
			o.ports = append(o.ports, a)
		}
	}
	return o
}

func everyPort() []hostfirewall.Allow {
	return []hostfirewall.Allow{{Protocol: "tcp", Low: 1, High: 65535}, {Protocol: "udp", Low: 1, High: 65535}}
}

// decides goes through the rules in order: the first one that settles the whole of a, or blocks a part of it, decides.
func (f *oldFamily) decides(a hostfirewall.Allow) verdict {
	if f == nil {
		return unread
	}
	for _, r := range f.rules {
		allows := r.Action == firewall.ActionAllow
		if r.other || r.Limited && !r.Unclear || !slices.ContainsFunc(r.ports, a.Overlaps) {
			continue
		}
		switch {
		case r.Unclear && !allows:
			return unsure
		case r.Unclear: // it can only let in more
		case !allows:
			return blocked
		case slices.ContainsFunc(r.ports, func(p hostfirewall.Allow) bool { return p.Contains(a) }):
			return open
		}
	}
	if f.open {
		return open
	}
	return blocked
}

// openingsOf splits the rules into the ports they open for everyone and the rules that are no such opening.
func openingsOf(list firewall.RuleList) (openings []hostchange.OldOpening, left []hostchange.RestoreCheck, err error) {
	v4, v6 := readFamily(list.IPv4), readFamily(list.IPv6)
	seen := map[hostfirewall.Allow]bool{}
	var named []firewall.Rule
	total := 0
	for _, f := range []*oldFamily{v4, v6} {
		if f == nil {
			continue
		}
		for _, r := range f.rules {
			if total += len(r.ports) + 1; total > maxOldPorts {
				return nil, nil, ErrTooManyRules
			}
			if why := noOpening(r); why != "" {
				if !slices.ContainsFunc(named, func(n firewall.Rule) bool { return reflect.DeepEqual(n, r.Rule) }) {
					named, left = append(named, r.Rule), leftRule(left, ruleText(r.Rule), why)
				}
				continue
			}
			for _, a := range r.ports {
				if !seen[a] {
					seen[a] = true
					openings = append(openings, oldOpening(a, v4.decides(a), v6.decides(a)))
				}
			}
		}
	}
	if v4 != nil && v4.open || v6 != nil && v6.open {
		left = leftRule(left, "default allow", "the old firewall let in whatever no rule blocked. Only the ports it names are taken over")
	}
	return openings, left, nil
}

// oldOpening is the opening with what the rules before it say.
func oldOpening(a hostfirewall.Allow, v4, v6 verdict) hostchange.OldOpening {
	o := hostchange.OldOpening{Allow: a}
	switch {
	case v4 == unsure || v6 == unsure:
		o.Problem = "a rule before it could not be read, so it is not certain that the port was open"
	case v4 != open && v6 != open:
		o.Problem = "a rule before it blocked the port on the old server"
	case v4 == blocked || v6 == blocked:
		o.Off = "it was open over one of IPv4 and IPv6 only. Here it would be open over both"
	case a.Covers("udp", 546) && a.Low == a.High:
		o.Off = "address assignment over DHCPv6, which the firewall of this server lets in by itself"
	}
	return o
}

// noOpening says why a rule opens no port for everyone, empty when it does.
func noOpening(r oldRule) string {
	switch {
	case r.Unclear:
		return "Qatlas Host could not read this rule on the old server, and it does not guess"
	case r.Action != firewall.ActionAllow:
		return "it blocks, and this step only opens ports"
	case r.Limited:
		return "it holds for some senders or one interface only, or limits how often. Opening the port for everyone would let in more than before"
	case r.other:
		return "it names no port of tcp or udp"
	case len(r.Ports) == 0:
		return "it lets everything in, which is no opening of a port"
	}
	return ""
}

func ruleText(r firewall.Rule) string {
	proto := r.Protocol
	if proto == "" {
		proto = "any protocol"
	}
	ports := "all ports"
	if len(r.Ports) > 0 {
		ports = strings.Join(r.Ports, ",")
	}
	return r.Action + " " + proto + " " + ports
}

// leftRule adds a row for what is not taken over.
func leftRule(left []hostchange.RestoreCheck, text, why string) []hostchange.RestoreCheck {
	return append(left, hostchange.RestoreCheck{ID: fmt.Sprintf("old-rule-%d", len(left)+1), Kind: hostchange.ServiceGroupInfo, Name: text, Problem: why})
}
