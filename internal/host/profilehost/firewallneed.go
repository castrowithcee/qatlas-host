package profilehost

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// fwNeed is one comparison of wanted ports with a firewall that was read.
type fwNeed struct {
	profile.FirewallNeed
	r    *fwReading
	ctx  context.Context
	want []profile.FirewallPort
}

func portText(port int, proto string) string { return strconv.Itoa(port) + "/" + proto }

func (n *fwNeed) differ(text string) { n.Differences = append(n.Differences, text) }

// note adds the note with its values, none without values.
func (n *fwNeed) note(prefix string, values []string) {
	if len(values) > 0 {
		n.Notes = append(n.Notes, prefix+strings.Join(values, ", "))
	}
}

// step plans the step where its action would run, else it names port and the reason why not.
func (n *fwNeed) step(s profile.Step, port string) {
	err := n.r.h.Refusal(n.ctx, s.Action, s.Args...)
	if err == nil && n.r.seen.Leads == leadsUFW && len(s.Args) == 3 && strings.Contains(s.Args[2], "'") {
		err = errors.New("ufw takes no reason with the character '")
	}
	if err != nil {
		if port != "" {
			port += ": "
		}
		n.differ(profile.FirewallByHand + port + err.Error())
		return
	}
	n.Steps = append(n.Steps, s)
}

// wanted plans the ports of the profile that are closed, and the reasons of those that are open without one.
func (n *fwNeed) wanted() {
	var reasons []profile.Step
	var seen []string
	for _, p := range n.want {
		text := portText(p.Port, p.Proto)
		if slices.Contains(seen, text) {
			continue
		}
		seen = append(seen, text)
		layers, reason := n.r.open(p.Port, p.Proto)
		args := []string{strconv.Itoa(p.Port), p.Proto, p.Reason}
		switch {
		case layers == len(n.r.layers) && (reason != "" || p.Reason == profile.NoReason):
		case layers == len(n.r.layers):
			n.differ(profile.FirewallNoReason + text)
			reasons = append(reasons, profile.Step{Action: hostchange.ActionFirewallReasonSet, Args: args})
		case p.Proto == "tcp" && p.Port == n.r.sshNext:
			n.note(profile.FirewallSSHOpens, []string{text})
		case n.r.owner(p.Port, p.Proto) == "SSH":
			n.differ(profile.FirewallSSHShut + text)
		default:
			n.differ(profile.FirewallMissing + text + n.only(p.Port, p.Proto))
			n.step(profile.Step{Action: hostchange.ActionFirewallOpen, Args: args}, text)
		}
	}
	for _, s := range reasons {
		n.step(s, s.Args[0]+"/"+s.Args[1])
	}
}

// only names the layers that let the port in where others do not.
func (n *fwNeed) only(port int, proto string) string {
	var in []string
	for _, l := range n.r.layers {
		if o := l.Decides(port, proto); o != nil && !o.Blocks {
			in = append(in, l.Name)
		}
	}
	if len(in) == 0 {
		return ""
	}
	return " (open only: " + strings.Join(in, ", ") + ")"
}

func (n *fwNeed) isWanted(port int, proto string) bool {
	return slices.ContainsFunc(n.want, func(p profile.FirewallPort) bool { return p.Port == port && p.Proto == proto })
}

// containers plans the firewall for containers where Docker publishes ports past the firewall. Where it is on, a port
// that a container publishes and the firewall keeps shut is noted.
func (n *fwNeed) containers() {
	var all, shut []string
	for _, p := range n.r.published {
		text := portText(p.Port, p.Protocol)
		all = append(all, text)
		if layers, _ := n.r.open(p.Port, p.Protocol); layers == 0 && !n.isWanted(p.Port, p.Protocol) {
			shut = append(shut, text)
		}
	}
	switch backend := hostfirewall.DockerBackend(n.r.h.Env.FS); {
	case backend == "" || backend == hostfirewall.DockerOff:
	case n.r.seen.ContainersOn:
		n.note(profile.FirewallPublished, shut)
	default:
		text := profile.FirewallContainers
		if len(all) > 0 {
			text += ": " + strings.Join(all, ", ")
		}
		n.differ(text)
		n.step(profile.Step{Action: hostchange.ActionFirewallContainers}, "")
	}
}

// extras plans the closing of every open port that the profile does not name, each on its own. A port of SSH or of the
// VPN of qhost is only noted, and a rule that opens more than one port with one protocol is only shown.
func (n *fwNeed) extras() {
	ports, byHand := n.openings()
	var kept []string
	for _, p := range ports {
		text := portText(p.Low, p.Protocol)
		layers, reason := n.r.open(p.Low, p.Protocol)
		if layers == 0 || n.isWanted(p.Low, p.Protocol) {
			continue
		}
		if owner := n.r.owner(p.Low, p.Protocol); owner != "" {
			kept = append(kept, text+" ("+owner+")")
			continue
		}
		if others := n.otherRules(p); len(others) > 0 {
			byHand = append(byHand, slices.DeleteFunc(others, func(s string) bool { return slices.Contains(byHand, s) })...)
			continue
		}
		use := n.r.use(p.Low, p.Protocol, reason)
		n.differ(profile.FirewallExtra + text + useText(use))
		n.step(profile.Step{Action: hostchange.ActionFirewallClose, Args: []string{strconv.Itoa(p.Low), p.Protocol}, Port: &use}, text)
	}
	if len(byHand) > 0 {
		n.differ(profile.FirewallExtraByHand + strings.Join(byHand, ", "))
	}
	n.note(profile.FirewallKept, kept)
}

// openings are the single ports that rules for everyone name, sorted, and the other rules that open more than is wanted.
func (n *fwNeed) openings() (ports []hostfirewall.Allow, more []string) {
	for _, l := range n.r.layers {
		for _, o := range l.Openings {
			single := o.Low > 0 && o.Low == o.High
			switch {
			case o.Scoped || o.Blocks:
			case single && !slices.Contains(ports, o.Allow):
				ports = append(ports, o.Allow)
			case !single && !slices.Contains(more, o.Label()) && n.opensMore(o):
				more = append(more, o.Label())
			}
		}
	}
	slices.SortFunc(ports, func(a, b hostfirewall.Allow) int {
		return cmp.Or(cmp.Compare(a.Low, b.Low), cmp.Compare(a.Protocol, b.Protocol))
	})
	return ports, more
}

// opensMore says that the rule opens a port that is neither wanted nor one of SSH or the VPN, or that this is not known.
func (n *fwNeed) opensMore(o hostfirewall.Opening) bool {
	for p := o.Low; p > 0 && p <= o.High; p++ {
		if !n.isWanted(p, o.Protocol) && n.r.owner(p, o.Protocol) == "" {
			return true
		}
	}
	return o.Low == 0
}

// otherRules are the rules that keep the port open when firewall.close removed its own. The service ssh is not one:
// firewall.close removes it once SSH left the port, which is why it is asked first.
func (n *fwNeed) otherRules(p hostfirewall.Allow) []string {
	var out []string
	for _, l := range n.r.layers {
		for _, o := range l.Openings {
			own := o.Low == o.High && (o.By == "" || o.By == hostfirewall.ServiceBy("ssh"))
			if o.Low > 0 && !o.Scoped && !o.Blocks && !own && o.Contains(p) && !slices.Contains(out, o.Label()) {
				out = append(out, o.Label())
			}
		}
	}
	return out
}

// useText is what is known of the port, for the comparison. The reason and the names come from others, so they are quoted.
func useText(u profile.PortUse) string {
	var parts []string
	if u.Reason != "" {
		parts = append(parts, fmt.Sprintf("reason %q", u.Reason))
	}
	if len(u.Listening) > 0 {
		parts = append(parts, fmt.Sprintf("listening: %q", strings.Join(u.Listening, ", ")))
	}
	if u.Docker {
		parts = append(parts, "published by Docker")
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// scoped notes the rules that do not hold for everyone and the zones that are not compared.
func (n *fwNeed) scoped() {
	var some []string
	for _, l := range n.r.layers {
		for _, o := range l.Openings {
			if o.Scoped && !slices.Contains(some, o.Label()) {
				some = append(some, o.Label())
			}
		}
	}
	n.note(profile.FirewallScoped, some)
	n.note(profile.FirewallZones, n.r.zones)
}
