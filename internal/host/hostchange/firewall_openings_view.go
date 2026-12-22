package hostchange

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// openingRule is a port or range that the firewall of this host lets everyone in on or blocks for everyone.
type openingRule struct {
	hostfirewall.Allow
	blocks bool
	// shared says that a service of firewalld or a rule of ufw for more than this one port decides it. No change of an
	// opening makes or removes such a rule, and firewalld merges ports only with ports.
	shared bool
	// planned is an opening of the same run.
	planned bool
}

// openingLayer is one configuration of the firewall: ufw has one without a name, firewalld those of layerRuntime and
// layerPermanent. The rules are in the order in which they decide.
type openingLayer struct {
	name  string
	rules []openingRule
}

// openingView is the firewall of this host as far as it decides for everyone; running are the ports of the running
// default zone as firewalld lists them.
type openingView struct {
	kind, zone string
	layers     []openingLayer
	running    []string
}

// openingVerdict says what the opening of a port meets here: it is open already, a problem rules it out, or it clashes
// with another opening of the run. layers are the configurations that lack it.
type openingVerdict struct {
	present        bool
	problem, clash string
	layers         []string
}

// openingView reads the firewall of the kind; zone is that of a recorded change, empty for the default zone.
func (h FirewallHost) openingView(ctx context.Context, kind, zone string) (openingView, error) {
	v := openingView{kind: kind, zone: zone}
	if kind == fwUFW {
		tuples, err := hostfirewall.ReadUFWTuples(h.Env.FS)
		if err != nil {
			return v, Refusef("the rules of the firewall cannot be read: %v", err)
		}
		v.layers = []openingLayer{{rules: tupleRules(tuples)}}
		return v, nil
	}
	if zone == "" {
		var err error
		if v.zone, err = hostfirewall.FirewalldDefaultZone(ctx, h.Env); err != nil {
			return v, Refusef("the default zone of firewalld cannot be read: %v", err)
		}
	}
	ports, err := h.firewalldPorts(ctx, v.zone)
	if err != nil {
		return v, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	services, err := h.firewalldServices(ctx, v.zone)
	if err != nil {
		return v, Refusef("the rules of the firewall cannot be read: %v", err)
	}
	v.running = ports[layerRuntime]
	for _, name := range []string{layerRuntime, layerPermanent} {
		l := openingLayer{name: name}
		l.add(ports[name], false)
		for _, s := range services[name] {
			opens, err := hostfirewall.FirewalldServicePorts(ctx, h.Env, s)
			if err != nil {
				continue // counts as closed, so the port is opened besides
			}
			l.add(opens, true)
		}
		v.layers = append(v.layers, l)
	}
	return v, nil
}

func (l *openingLayer) add(specs []string, shared bool) {
	for _, s := range specs {
		if a, ok := hostfirewall.ParseFirewalldSpec(s); ok {
			l.rules = append(l.rules, openingRule{Allow: a, shared: shared})
		}
	}
}

// tupleRules are the rules of ufw that decide for everyone.
func tupleRules(tuples []hostfirewall.UFWTuple) []openingRule {
	var out []openingRule
	for _, t := range tuples {
		if !t.Everyone {
			continue
		}
		ports := t.Ports
		if len(ports) == 0 {
			ports = []hostfirewall.Allow{{Low: 1, High: 65535}}
		}
		for _, proto := range []string{"tcp", "udp"} {
			if t.Protocol != "" && t.Protocol != proto {
				continue
			}
			for _, a := range ports {
				a.Protocol = proto
				out = append(out, openingRule{Allow: a, blocks: !t.Opens() || t.Unread,
					shared: t.Protocol == "" || t.Profile || len(t.Ports) != 1 || t.Action != "allow"})
			}
		}
	}
	return out
}

// decides is the first rule that opens all of a or blocks a part of it, nil when none does. Openings of the same run
// do not count.
func (l openingLayer) decides(a hostfirewall.Allow) *openingRule {
	for i, r := range l.rules {
		if !r.planned && (r.blocks && r.Overlaps(a) || !r.blocks && r.Contains(a)) {
			return &l.rules[i]
		}
	}
	return nil
}

func (v openingView) lets(port int) bool {
	r := v.layers[0].decides(hostfirewall.Allow{Protocol: "tcp", Low: port, High: port})
	return r != nil && !r.blocks
}

// judge says what the opening a meets. ssh are the ports of the SSH server of this host: how it is reached is never
// changed here, so a port of it that is not open for everyone rules the opening out.
func (v openingView) judge(a hostfirewall.Allow, ssh []int) openingVerdict {
	var out openingVerdict
	for _, l := range v.layers {
		switch r := l.decides(a); {
		case r == nil:
			out.layers = append(out.layers, l.name)
		case r.blocks:
			out.problem = "a rule of this server blocks " + r.String() + " for everyone, and rules that are here stay"
			return out
		}
	}
	if len(out.layers) == 0 {
		out.present = true
		return out
	}
	for _, p := range ssh {
		if a.Covers("tcp", p) && !v.lets(p) {
			out.problem = fmt.Sprintf("SSH listens on port %d here and the firewall does not let everyone in on it. This step never changes how SSH is reached", p)
			return out
		}
	}
	if v.kind == fwFirewalld {
		v.merges(a, &out)
	}
	return out
}

// merges fills in why firewalld cannot hold a next to a port or range: it would merge them, and taking a back would then
// also close what was open before.
func (v openingView) merges(a hostfirewall.Allow, out *openingVerdict) {
	for _, l := range v.layers {
		for _, r := range l.rules {
			switch {
			case r.shared || !r.Overlaps(a) || !slices.Contains(out.layers, l.name):
			case r.planned:
				out.clash = r.String()
			default:
				out.problem = "it overlaps with " + r.String() + ", which is open here, and firewalld would merge both. Open the missing ports yourself with " + ActionFirewallOpen
				return
			}
		}
	}
}

// plan adds an opening of the run.
func (v openingView) plan(a hostfirewall.Allow) {
	for i := range v.layers {
		v.layers[i].rules = append(v.layers[i].rules, openingRule{Allow: a, planned: true})
	}
}

// without is the view as if the recorded openings were gone.
func (v openingView) without(openings []opening) openingView {
	out := v
	out.layers = nil
	for _, l := range v.layers {
		var rules []openingRule
		for _, r := range l.rules {
			ours := !r.shared && !r.blocks && slices.ContainsFunc(openings, func(o opening) bool {
				return o.allow() == r.Allow && (l.name == "" || slices.Contains(o.Layers, l.name))
			})
			if !ours {
				rules = append(rules, r)
			}
		}
		out.layers = append(out.layers, openingLayer{name: l.name, rules: rules})
	}
	return out
}

// holds are the configurations that hold the opening as it was made; ufw answers with one empty name.
func (v openingView) holds(o opening) []string {
	var out []string
	for _, l := range v.layers {
		if (l.name == "" || slices.Contains(o.Layers, l.name)) && slices.ContainsFunc(l.rules, func(r openingRule) bool {
			return !r.shared && !r.blocks && r.Allow == o.allow()
		}) {
			out = append(out, l.name)
		}
	}
	return out
}

// widestFirst orders openings so that a range comes before the ports it holds.
func widestFirst(a, b hostfirewall.Allow) int {
	if d := (b.High - b.Low) - (a.High - a.Low); d != 0 {
		return d
	}
	if a.Low != b.Low {
		return a.Low - b.Low
	}
	return strings.Compare(a.Protocol, b.Protocol)
}
