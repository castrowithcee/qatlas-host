package profilehost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Firewall is how the building block firewall reads the host: Host as the actions of the firewall do, and Look the report
// of the firewall, which lies outside the host part.
type Firewall struct {
	Host func() hostchange.FirewallHost
	Look func(ctx context.Context, env hostfirewall.Env) FirewallSeen
}

// The firewalls that qhost leads, and the name for none.
const (
	leadsUFW       = "ufw"
	leadsFirewalld = "firewalld"
	leadsNone      = "none"
)

// FirewallSeen is what the report of the firewall says: which firewall leads the host, one of the names above or that of
// a firewall qhost does not lead, whether the firewall for containers is on, and what listens for other hosts.
type FirewallSeen struct {
	Leads        string
	ContainersOn bool
	Listening    []Listener
}

// Listener is a port of the host with the program that listens on it, or its user where the program is not known.
type Listener struct {
	Port              int
	Protocol, Program string
}

// fwReading is the firewall as it was read before wanted ports are compared with it.
type fwReading struct {
	h    hostchange.FirewallHost
	seen FirewallSeen
	// layers are empty unless ufw or firewalld leads. zones are those of firewalld that are not compared.
	layers []hostfirewall.OpeningLayer
	zones  []string
	// kept are the reasons in the file of qhost, for firewalld.
	kept      []hostfirewall.PortReason
	published []hostfirewall.OpenPort
	// ssh are the ports of SSH, sshNext the one it moves to and vpn the port of the hub of qhost, 0 for none. No step
	// closes any of them.
	ssh          []int
	sshNext, vpn int
}

// readFirewall reads the firewall, which needs root. want is the entry ssh of the same profile. Where a firewall that
// qhost leads is on, the ports of SSH and of the VPN must be known: without them no comparison is made, so no step could
// close one of them.
func readFirewall(ctx context.Context, fw Firewall, sshd SSH, want profile.SSHWant) (profile.FirewallPlanner, error) {
	r, err := newFirewallReading(ctx, fw, sshd, want)
	if err != nil {
		return nil, err
	}
	// A comparison asks more than once for the same entry.
	var last []profile.FirewallPort
	var need *profile.FirewallNeed
	return func(want []profile.FirewallPort) profile.FirewallNeed {
		if need == nil || !slices.Equal(want, last) {
			n := r.need(ctx, want)
			last, need = want, &n
		}
		return *need
	}, nil
}

func newFirewallReading(ctx context.Context, fw Firewall, sshd SSH, want profile.SSHWant) (*fwReading, error) {
	if fw.Host == nil || fw.Look == nil || sshd.Host == nil {
		return nil, errors.New("no access to the firewall")
	}
	r := &fwReading{h: remembered(fw.Host())}
	r.seen = fw.Look(ctx, r.h.Env)
	if r.leads() {
		if err := r.read(ctx, sshd.Host(), want); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// remembered runs each program of the host once: the actions ask the same again for every port.
func remembered(h hostchange.FirewallHost) hostchange.FirewallHost {
	type answer struct {
		out []byte
		err error
	}
	seen, run := map[string]answer{}, h.Env.Run
	h.Env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		key := strings.Join(append([]string{name}, args...), "\x00")
		a, ok := seen[key]
		if !ok {
			a.out, a.err = run(ctx, name, args...)
			seen[key] = a
		}
		return a.out, a.err
	}
	var ports []int
	read := h.SSHPorts
	h.SSHPorts = func(ctx context.Context) (_ []int, err error) {
		if len(ports) == 0 {
			ports, err = read(ctx)
		}
		return ports, err
	}
	return h
}

func (r *fwReading) leads() bool { return r.seen.Leads == leadsUFW || r.seen.Leads == leadsFirewalld }

func (r *fwReading) read(ctx context.Context, sshd hostchange.SSHHost, want profile.SSHWant) (err error) {
	if r.ssh, err = sshd.ListenPorts(ctx); err != nil {
		return fmt.Errorf("the port of SSH is not known: %w", err)
	}
	for _, l := range r.seen.Listening {
		if l.Program == "sshd" && l.Protocol == "tcp" {
			r.ssh = append(r.ssh, l.Port)
		}
	}
	slices.Sort(r.ssh)
	r.ssh = slices.Compact(r.ssh)
	if next, _, differs := (sshReading{h: sshd, ports: r.ssh}).target(want); differs {
		r.sshNext = next
	}
	if r.vpn, err = r.h.VPNPort(); err != nil {
		return fmt.Errorf("the port of the VPN is not known: %w", err)
	}
	if r.seen.Leads == leadsUFW {
		r.layers, err = hostfirewall.UFWLayers(r.h.Env.FS)
	} else if r.layers, r.zones, err = hostfirewall.FirewalldLayers(ctx, r.h.Env); err == nil {
		r.kept, _, err = hostfirewall.ReadReasons(r.h.Env.FS)
	}
	if err != nil {
		return fmt.Errorf("the rules of the firewall cannot be read: %w", err)
	}
	if hostfirewall.DockerBackend(r.h.Env.FS) != "" {
		r.published = r.h.Published(ctx)
	}
	return nil
}

func (r *fwReading) need(ctx context.Context, want []profile.FirewallPort) profile.FirewallNeed {
	n := fwNeed{r: r, ctx: ctx, want: want}
	switch {
	case r.seen.Leads == leadsNone:
		n.differ(profile.FirewallOff)
		n.step(profile.Step{Action: hostchange.ActionFirewallEnable}, "")
	case !r.leads():
		n.differ(profile.FirewallForeign + r.seen.Leads)
	default:
		// The firewall for containers opens what is published and not open yet, so the wanted ports come before it with
		// their own reasons, and the ports to close after it.
		n.wanted()
		n.containers()
		n.extras()
		n.scoped()
	}
	return n.FirewallNeed
}

// open says how many layers let everyone in on the port, and the reason that the firewall has for it.
func (r *fwReading) open(port int, proto string) (layers int, reason string) {
	for _, l := range r.layers {
		if o := l.Decides(port, proto); o != nil && !o.Blocks {
			layers++
			if reason == "" {
				reason = o.Reason
			}
		}
	}
	if reason == "" {
		reason = hostfirewall.ReasonOf(r.kept, proto, port)
	}
	return layers, reason
}

// owner names what a port that no step closes belongs to, "" for any other port.
func (r *fwReading) owner(port int, proto string) string {
	switch {
	case proto == "tcp" && (slices.Contains(r.ssh, port) || port == r.sshNext):
		return "SSH"
	case proto == "udp" && port == r.vpn:
		return "VPN"
	}
	return ""
}

func (r *fwReading) isPublished(port int, proto string) bool {
	return slices.ContainsFunc(r.published, func(p hostfirewall.OpenPort) bool { return p.Port == port && p.Protocol == proto })
}

// use is what is known of the port for the question whether to close it.
func (r *fwReading) use(port int, proto, reason string) profile.PortUse {
	u := profile.PortUse{Reason: reason, Docker: r.isPublished(port, proto)}
	for _, l := range r.seen.Listening {
		if l.Port == port && l.Protocol == proto && !slices.Contains(u.Listening, l.Program) {
			u.Listening = append(u.Listening, l.Program)
		}
	}
	return u
}
