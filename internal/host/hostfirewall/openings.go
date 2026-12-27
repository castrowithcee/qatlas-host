package hostfirewall

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// Opening is one rule of the firewall for incoming connections, as far as it names ports of tcp or udp.
type Opening struct {
	// Allow is the port or range. Low is 0 where the rule cannot be reduced to one; By then says what it is.
	Allow
	// By names a rule that is more than one port with one protocol, such as a service. It is empty for the rule that
	// firewall.close removes, and for a range.
	By string
	// Scoped says the rule holds for some senders, addresses or interfaces only, Blocks that it keeps out.
	Scoped, Blocks bool
	Reason         string
}

// Label names the opening in a message.
func (o Opening) Label() string {
	switch {
	case o.Low == 0:
		return o.By
	case o.By == "":
		return o.Allow.String()
	}
	return o.Allow.String() + " " + o.By
}

// OpeningLayer is one part of the firewall that has to let a connection in by itself: an address family of ufw, or a
// configuration of firewalld. The openings are in the order in which they decide.
type OpeningLayer struct {
	Name     string
	Openings []Opening
}

// Decides is the first rule for everyone that names the port, nil when none does and the port is closed.
func (l OpeningLayer) Decides(port int, proto string) *Opening {
	want := Allow{Protocol: proto, Low: port, High: port}
	for i, o := range l.Openings {
		if !o.Scoped && o.Low > 0 && o.Contains(want) {
			return &l.Openings[i]
		}
	}
	return nil
}

// everyPort are all ports of both protocols.
func everyPort(by string) []Opening {
	return []Opening{{Allow: Allow{Protocol: "tcp", Low: 1, High: 65535}, By: by}, {Allow: Allow{Protocol: "udp", Low: 1, High: 65535}, By: by}}
}

// UFWLayers reads the rules of ufw for IPv4 and, unless ufw leaves IPv6 out, for IPv6. The files need root.
func UFWLayers(fsys fs.FS) ([]OpeningLayer, error) {
	defaults, err := ufwDefaults(fsys)
	if err != nil {
		return nil, err
	}
	var out []OpeningLayer
	for i, name := range userRuleFiles {
		data, err := fs.ReadFile(fsys, name)
		if i > 0 && (errors.Is(err, fs.ErrNotExist) || strings.EqualFold(defaults["IPV6"], "no")) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read /%s: %w", name, err)
		}
		l := OpeningLayer{Name: []string{"IPv4", "IPv6"}[i]}
		for _, t := range ParseUFWTuples(data) {
			if t.Unread {
				return nil, fmt.Errorf("/%s holds a rule whose ports cannot be read", name)
			}
			l.Openings = append(l.Openings, tupleOpenings(t)...)
		}
		if strings.EqualFold(defaults["DEFAULT_INPUT_POLICY"], "ACCEPT") {
			l.Openings = append(l.Openings, everyPort("default policy")...)
		}
		out = append(out, l)
	}
	return out, nil
}

func ufwDefaults(fsys fs.FS) (map[string]string, error) {
	data, err := fs.ReadFile(fsys, "etc/default/ufw")
	if err != nil {
		return nil, fmt.Errorf("read /etc/default/ufw: %w", err)
	}
	out := map[string]string{}
	for sc := bufio.NewScanner(bytes.NewReader(data)); sc.Scan(); {
		if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok {
			out[k] = strings.Trim(v, `"' `)
		}
	}
	return out, nil
}

func tupleOpenings(t UFWTuple) []Opening {
	by := ""
	switch {
	case t.Protocol != "" && t.Protocol != "tcp" && t.Protocol != "udp", !t.Opens() && !t.Everyone:
		return nil
	case t.Profile:
		by = "application profile"
	case t.Protocol == "" || len(t.Ports) != 1:
		by = "rule for more than one port"
	case t.Action == "limit":
		by = "limit rule"
	}
	ports := t.Ports
	if len(ports) == 0 {
		ports = []Allow{{Low: 1, High: 65535}}
	}
	var out []Opening
	for _, proto := range []string{"tcp", "udp"} {
		if t.Protocol != "" && t.Protocol != proto {
			continue
		}
		for _, a := range ports {
			a.Protocol = proto
			out = append(out, Opening{Allow: a, By: by, Scoped: !t.Everyone, Blocks: !t.Opens(), Reason: t.Comment})
		}
	}
	return out
}

// FirewalldLayers reads the default zone of firewalld in the running firewall and in the permanent configuration. others
// are the other zones that have a network interface or senders of their own, without that of Docker. Reasons are in
// ReasonsFile, not in the openings.
func FirewalldLayers(ctx context.Context, env Env) (layers []OpeningLayer, others []string, err error) {
	name, err := FirewalldDefaultZone(ctx, env)
	if err != nil {
		return nil, nil, err
	}
	for _, permanent := range []bool{false, true} {
		zones, err := FirewalldZones(ctx, env, permanent)
		if err != nil {
			return nil, nil, err
		}
		zone, ok := FindFirewalld(zones, name)
		if !ok {
			return nil, nil, fmt.Errorf("firewalld does not list its default zone %s", name)
		}
		l := OpeningLayer{Name: "running"}
		if permanent {
			l.Name = "permanent"
		}
		if l.Openings, err = zoneOpenings(ctx, env, zone); err != nil {
			return nil, nil, err
		}
		layers = append(layers, l)
		for _, z := range zones {
			if used := len(z.Items["interfaces"])+len(z.Items["sources"]) > 0; used && z.Name != name && z.Name != "docker" && !slices.Contains(others, z.Name) {
				others = append(others, z.Name)
			}
		}
	}
	return layers, others, nil
}

// zoneOpenings are the openings of the zone in the order firewalld decides: rich rules that keep out, then what the zone
// lets in, then rich rules that let in, then its target.
func zoneOpenings(ctx context.Context, env Env, zone FirewalldObject) ([]Opening, error) {
	var deny, accept []Opening
	for _, r := range zone.Items["rich rules"] {
		os, err := richOpenings(ctx, env, r)
		if err != nil {
			return nil, err
		}
		for _, o := range os {
			if o.Blocks {
				deny = append(deny, o)
			} else {
				accept = append(accept, o)
			}
		}
	}
	allow := portOpenings(zone.Items["ports"], "")
	for _, s := range zone.Items["services"] {
		os, err := serviceOpenings(ctx, env, s)
		if err != nil {
			return nil, err
		}
		allow = append(allow, os...)
	}
	for _, p := range zone.Items["source-ports"] {
		allow = append(allow, Opening{By: "source port " + p})
	}
	for _, f := range zone.Items["forward-ports"] {
		allow = append(allow, forwardOpening(f))
	}
	if slices.Contains(zone.Items["target"], "ACCEPT") {
		accept = append(accept, everyPort("target of the zone")...)
	}
	return slices.Concat(deny, allow, accept), nil
}

// portOpenings leaves out ports of other protocols than tcp and udp.
func portOpenings(specs []string, by string) []Opening {
	var out []Opening
	for _, s := range specs {
		if a, ok := ParseFirewalldSpec(s); ok {
			out = append(out, Opening{Allow: a, By: by})
		}
	}
	return out
}

// forwardOpening reads "port=80:proto=tcp:toport=8080:toaddr=".
func forwardOpening(f string) Opening {
	v := map[string]string{}
	for _, part := range strings.Split(f, ":") {
		key, value, _ := strings.Cut(part, "=")
		v[key] = value
	}
	if a, ok := ParseFirewalldSpec(v["port"] + "/" + v["proto"]); ok {
		return Opening{Allow: a, By: "forwarding"}
	}
	return Opening{By: "forwarding " + f}
}

// ServiceBy is the By of an opening that the service of firewalld makes.
func ServiceBy(service string) string { return "service " + service }

func serviceOpenings(ctx context.Context, env Env, service string) ([]Opening, error) {
	by := ServiceBy(service)
	if !serviceName.MatchString(service) {
		return nil, fmt.Errorf("%q is no service of firewalld", service)
	}
	out, err := env.Run(ctx, FirewallCmd, "--info-service="+service)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd --info-service=%s: %w", service, err)
	}
	info, ok := FindFirewalld(parseFirewalldList(string(out)), service)
	if !ok {
		return nil, fmt.Errorf("firewalld does not describe its service %s", service)
	}
	os := portOpenings(info.Items["ports"], by)
	if len(info.Items["includes"])+len(info.Items["source-ports"]) > 0 {
		os = append(os, Opening{By: by})
	}
	for i := range os {
		os[i].Scoped = len(info.Items["destination"]) > 0
	}
	return os, nil
}

var (
	richOpeningPort    = regexp.MustCompile(`\sport port="([0-9-]+)" protocol="(\w+)"`)
	richOpeningService = regexp.MustCompile(`\sservice name="([^"]+)"`)
	richOpeningAction  = regexp.MustCompile(`\s(accept|reject|drop)(\s|$)`)
	richOpeningScope   = regexp.MustCompile(`\s(source|destination) `)
	richOpeningOther   = regexp.MustCompile(`\s(icmp-block|icmp-type|protocol value|masquerade)`)
)

// richOpenings reads a rich rule. One that keeps out some senders only, or decides no port, gives none.
func richOpenings(ctx context.Context, env Env, rule string) ([]Opening, error) {
	action := richOpeningAction.FindStringSubmatch(rule)
	scoped := richOpeningScope.MatchString(rule)
	if action == nil || richOpeningOther.MatchString(rule) || scoped && action[1] != "accept" {
		return nil, nil
	}
	out := []Opening{{By: rule}}
	if m := richOpeningPort.FindStringSubmatch(rule); m != nil {
		out = portOpenings([]string{m[1] + "/" + m[2]}, "rich rule")
	} else if m := richOpeningService.FindStringSubmatch(rule); m != nil {
		var err error
		if out, err = serviceOpenings(ctx, env, m[1]); err != nil {
			return nil, err
		}
	} else if action[1] != "accept" {
		out = everyPort("rich rule")
	}
	for i := range out {
		out[i].Scoped, out[i].Blocks = out[i].Scoped || scoped, action[1] != "accept"
		if out[i].Low > 0 {
			out[i].By = "rich rule"
		}
	}
	return out, nil
}
