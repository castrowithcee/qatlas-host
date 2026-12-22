package hostchange

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// Before qhost says that SSH is open only through the VPN under firewalld, it reads every other way in: the zones that
// are in use, the policies into the host and the direct rules, in both configurations. What the change itself takes away,
// the SSH port and the service ssh of the default zone, does not count, nor does a rule whose senders are in the VPN.

// sshWays reads the rules of firewalld for one port of the SSH server.
type sshWays struct {
	env      hostfirewall.Env
	port     int
	network  netip.Prefix
	services map[string]bool
	err      error
}

// wayList collects the ways in, each with the place and the configuration that has it.
type wayList []string

func (l *wayList) add(layer, place string, ways ...string) {
	for _, way := range ways {
		if s := place + ": " + way + " (" + layer + " configuration)"; !slices.Contains(*l, s) {
			*l = append(*l, s)
		}
	}
}

// sshOtherWays names what else lets SSH in; empty when only the SSH port and the service ssh of the default zone do.
func (h FirewallHost) sshOtherWays(ctx context.Context, zone string, port int, network netip.Prefix) ([]string, error) {
	w := &sshWays{env: h.Env, port: port, network: network, services: map[string]bool{}}
	var out wayList
	active, err := w.zones(ctx, zone, &out)
	if err != nil {
		return nil, err
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		if err := w.policiesAndDirect(ctx, l, active, &out); err != nil {
			return nil, err
		}
	}
	return out, w.err
}

// zones reads the zones in use and returns their names. A zone in use in one configuration counts in both:
// NetworkManager, for one, binds interfaces at runtime only.
func (w *sshWays) zones(ctx context.Context, zone string, out *wayList) ([]string, error) {
	listed := map[string][]hostfirewall.FirewalldObject{}
	active := []string{zone, "ANY"}
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, w.env, l == layerPermanent)
		if err != nil {
			return nil, err
		}
		listed[l] = zones
		for _, z := range zones {
			if zoneInUse(z) {
				active = append(active, z.Name)
			}
		}
	}
	for _, l := range []string{layerRuntime, layerPermanent} {
		for _, z := range listed[l] {
			if slices.Contains(active, z.Name) {
				out.add(l, "the zone "+z.Name, w.ways(ctx, z, z.Name == zone)...)
			}
		}
	}
	return active, nil
}

// policiesAndDirect reads the policies from a zone in use into the host and the direct rules of one configuration.
func (w *sshWays) policiesAndDirect(ctx context.Context, l string, active []string, out *wayList) error {
	policies, err := hostfirewall.FirewalldPolicies(ctx, w.env, l == layerPermanent)
	if err != nil {
		return err
	}
	for _, p := range policies {
		from := slices.ContainsFunc(p.Items["ingress-zones"], func(z string) bool { return slices.Contains(active, z) })
		if from && slices.Contains(p.Items["egress-zones"], "HOST") {
			out.add(l, "the policy "+p.Name, w.ways(ctx, p, false)...)
		}
	}
	direct, err := w.env.Run(ctx, hostfirewall.FirewallCmd, layerArgs(l, "--direct", "--get-all-rules")...)
	if err != nil {
		return err
	}
	for _, r := range strings.Split(string(direct), "\n") {
		if w.directOpens(strings.Fields(r)) {
			out.add(l, "firewalld", "the direct rule "+r)
		}
	}
	return nil
}

// zoneInUse says a zone takes traffic from somewhere else than this host itself. The zone docker, which Docker makes for
// the networks of its own containers, does not count while it has no sources.
func zoneInUse(z hostfirewall.FirewalldObject) bool {
	if len(z.Items["sources"]) > 0 {
		return true
	}
	return z.Name != "docker" && slices.ContainsFunc(z.Items["interfaces"], func(i string) bool { return i != "lo" })
}

// ways names what of a zone or policy lets SSH in. In the default zone the SSH port and the service ssh that opens
// exactly this port are left out, since the change takes them away.
func (w *sshWays) ways(ctx context.Context, o hostfirewall.FirewalldObject, isDefault bool) []string {
	var out []string
	if slices.Contains(o.Items["target"], "ACCEPT") {
		out = append(out, "the target ACCEPT")
	}
	for _, s := range o.Items["services"] {
		if isDefault && s == firewalldSSH && w.onlySSHPort(ctx) {
			continue
		}
		if w.serviceOpens(ctx, s) {
			out = append(out, "the service "+s)
		}
	}
	if !isDefault && covers(o.Items["ports"], w.port) {
		out = append(out, fmt.Sprintf("the port %d/tcp", w.port))
	}
	out = append(out, w.tcpWays(o)...)
	for _, r := range o.Items["rich rules"] {
		if w.ruleOpens(ctx, r) {
			out = append(out, "the rich rule "+r)
		}
	}
	return out
}

// tcpWays names the lists of a zone or policy that let TCP in without naming the port as one of their own.
func (w *sshWays) tcpWays(o hostfirewall.FirewalldObject) []string {
	var out []string
	if slices.Contains(o.Items["protocols"], "tcp") {
		out = append(out, "the protocol tcp")
	}
	for _, p := range o.Items["source-ports"] {
		if strings.HasSuffix(p, "/tcp") {
			out = append(out, "the source port "+p)
		}
	}
	for _, f := range o.Items["forward-ports"] {
		if strings.Contains(f, "proto=tcp:") && strings.HasSuffix(f, fmt.Sprintf("toport=%d:toaddr=", w.port)) {
			out = append(out, "the port forwarding "+f)
		}
	}
	return out
}

var (
	quoted     = regexp.MustCompile(`"[^"]*"`)
	ruleSource = regexp.MustCompile(` source address="([^"]+)"`)
	rulePort   = regexp.MustCompile(` port port="([0-9-]+)" protocol="tcp"`)
	ruleName   = regexp.MustCompile(` service name="([^"]+)"`)
	ruleProto  = regexp.MustCompile(` protocol value="([^"]+)"`)
)

// ruleOpens says a rich rule lets SSH in from outside the VPN.
func (w *sshWays) ruleOpens(ctx context.Context, rule string) bool {
	if m := ruleSource.FindStringSubmatch(rule); m != nil && inNetwork(m[1], w.network) {
		return false
	}
	if strings.Contains(rule, " forward-port ") {
		return strings.Contains(rule, fmt.Sprintf(`to-port="%d"`, w.port)) && !strings.Contains(rule, "to-addr=")
	}
	if !slices.Contains(strings.Fields(quoted.ReplaceAllString(rule, `""`)), "accept") {
		return false
	}
	switch {
	case strings.Contains(rule, " source-port "):
		return strings.Contains(rule, `protocol="tcp"`)
	case ruleName.MatchString(rule):
		return w.serviceOpens(ctx, ruleName.FindStringSubmatch(rule)[1])
	case strings.Contains(rule, " port port="):
		m := rulePort.FindStringSubmatch(rule)
		return m != nil && covers([]string{m[1] + "/tcp"}, w.port)
	case ruleProto.MatchString(rule):
		return ruleProto.FindStringSubmatch(rule)[1] == "tcp"
	}
	return !strings.Contains(rule, " icmp-") && !strings.Contains(rule, " masquerade")
}

func inNetwork(source string, network netip.Prefix) bool {
	if a, err := netip.ParseAddr(source); err == nil {
		return network.Contains(a)
	}
	p, err := netip.ParsePrefix(source)
	return err == nil && p.Bits() >= network.Bits() && network.Contains(p.Addr())
}

// directOpens says a direct rule of the chain INPUT can let SSH in.
func (w *sshWays) directOpens(f []string) bool {
	if len(f) < 5 || f[2] != "INPUT" || iptablesOption(f, "-j") != "ACCEPT" || iptablesOption(f, "-i") == "lo" {
		return false
	}
	if p := iptablesOption(f, "-p"); p != "" && p != "tcp" {
		return false
	}
	if p := iptablesOption(f, "--dport"); p != "" && p != strconv.Itoa(w.port) && !strings.Contains(p, ":") {
		return false
	}
	return !inNetwork(iptablesOption(f, "-s"), w.network)
}

// serviceOpens says a service opens the SSH port or all of TCP, itself or through a service it includes.
func (w *sshWays) serviceOpens(ctx context.Context, name string) bool {
	if v, ok := w.services[name]; ok {
		return v
	}
	w.services[name] = false // a service that includes itself ends here
	ports, protocols, includes, err := hostfirewall.FirewalldServiceInfo(ctx, w.env, name)
	if err != nil {
		w.err = err
		return false
	}
	v := covers(ports, w.port) || slices.Contains(protocols, "tcp") ||
		slices.ContainsFunc(includes, func(s string) bool { return w.serviceOpens(ctx, s) })
	w.services[name] = v
	return v
}

// onlySSHPort says the service ssh opens exactly the port of the SSH server, so that removing it closes nothing else.
func (w *sshWays) onlySSHPort(ctx context.Context) bool {
	return onlyPort(ctx, w.env, w.port)
}

func onlyPort(ctx context.Context, env hostfirewall.Env, port int) bool {
	ports, err := hostfirewall.FirewalldServicePorts(ctx, env, firewalldSSH)
	return err == nil && slices.Equal(ports, []string{strconv.Itoa(port) + "/tcp"})
}

// covers says the list of ports holds the TCP port, as an entry of its own or inside a range.
func covers(ports []string, port int) bool {
	return slices.Contains(ports, strconv.Itoa(port)+"/tcp") || hostfirewall.FirewalldInRange(ports, port, "tcp")
}

// vpnZoneRefusal refuses a zone that would take the traffic of the VPN away from the default zone, where the rule for
// the VPN goes.
func (h FirewallHost) vpnZoneRefusal(ctx context.Context, zone string, network netip.Prefix) error {
	for _, l := range []string{layerRuntime, layerPermanent} {
		zones, err := hostfirewall.FirewalldZones(ctx, h.Env, l == layerPermanent)
		if err != nil {
			return Refusef("the zones of firewalld cannot be read: %v", err)
		}
		for _, z := range zones {
			overlaps := slices.ContainsFunc(z.Items["sources"], func(s string) bool {
				p, err := netip.ParsePrefix(s)
				return err == nil && p.Overlaps(network)
			})
			if z.Name != zone && (overlaps || slices.Contains(z.Items["interfaces"], vpnhub.Interface)) {
				return Refusef("firewalld puts the traffic of the VPN into the zone %s (%s configuration) and not into the default zone %s, "+
					"where qhost lets the VPN reach SSH, so SSH stays open to everyone", z.Name, l, zone)
			}
		}
	}
	return nil
}
