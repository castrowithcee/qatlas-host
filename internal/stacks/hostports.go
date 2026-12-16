package stacks

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// HostPort is a range of ports of the host that a stack publishes to the outside; From equals To for one port.
// Protocol is tcp or udp.
type HostPort struct {
	From, To int
	Protocol string
}

// HostBinding is an entry of ports that takes ports of the host: its service and its address, empty for every address.
// Profiled says that the service has profiles and .env turns none on, so that it does not start.
type HostBinding struct {
	HostPort
	Service, IP string
	Profiled    bool
}

// PublishedHostPorts lists the ports of the host the compose files of s publish on an address that is not a
// loopback one, sorted; complete is that of HostBindings.
func PublishedHostPorts(s Stack) (ports []HostPort, complete bool) {
	bindings, complete := HostBindings(s)
	for _, b := range bindings {
		if !b.Loopback() && !slices.Contains(ports, b.HostPort) {
			ports = append(ports, b.HostPort)
		}
	}
	return ports, complete
}

// HostBindings lists the entries of ports of the compose files of s that name a port of the host, sorted, with udp,
// ranges and the variables of .env resolved. complete is false when an entry or a file cannot be read, such as one with
// a variable without a value, or comes from a file that include or extends names: s may then publish any port.
func HostBindings(s Stack) (out []HostBinding, complete bool) {
	complete = s.Err == nil && s.EnvErr == nil
	for _, f := range s.ComposeFiles {
		var doc struct {
			Include  any `yaml:"include"`
			Services map[string]struct {
				Extends  any   `yaml:"extends"`
				Profiles any   `yaml:"profiles"`
				Ports    []any `yaml:"ports"`
			} `yaml:"services"`
		}
		data, err := readBounded(s.Dir, f)
		if err != nil || yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc) != nil {
			complete = false
			continue
		}
		complete = complete && doc.Include == nil
		for name, svc := range doc.Services {
			complete = complete && svc.Extends == nil
			for _, e := range svc.Ports {
				b, published, ok := hostPortOf(e, s.Env)
				b.Service, b.Profiled = name, svc.Profiles != nil && s.Env["COMPOSE_PROFILES"] == ""
				switch {
				case !ok:
					complete = false
				case published && !slices.Contains(out, b):
					out = append(out, b)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b HostBinding) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(a.Service, b.Service), cmp.Compare(a.IP, b.IP))
	})
	return out, complete
}

// hostPortOf reads one entry of ports in the short or long syntax. published is false for an entry that names no
// port of the host; ok is false for one that cannot be read.
func hostPortOf(v any, env map[string]string) (b HostBinding, published, ok bool) {
	var host, proto string
	switch t := v.(type) {
	case int:
		return b, false, true
	case string:
		b.IP, host, proto, ok = shortPort(t, env)
	case map[string]any:
		b.IP, host, proto, ok = longPort(t, env)
	}
	if !ok || host == "" {
		return b, false, ok
	}
	b.HostPort, ok = portRange(host, proto)
	return b, ok, ok
}

// shortPort splits "[ip:]host:container[/protocol]"; host is empty without one.
func shortPort(s string, env map[string]string) (ip, host, proto string, ok bool) {
	s, missing := interpolate(s, env)
	if missing != "" {
		return "", "", "", false
	}
	spec, proto, _ := strings.Cut(s, "/")
	if parts := strings.Split(spec, ":"); len(parts) > 1 {
		ip, host = strings.Join(parts[:len(parts)-2], ":"), parts[len(parts)-2]
	}
	return ip, host, proto, true
}

func longPort(m map[string]any, env map[string]string) (ip, host, proto string, ok bool) {
	for key, to := range map[string]*string{"host_ip": &ip, "published": &host, "protocol": &proto} {
		if raw, there := m[key]; there && raw != nil {
			text, missing := interpolate(fmt.Sprint(raw), env)
			if missing != "" {
				return "", "", "", false
			}
			*to = text
		}
	}
	return ip, host, proto, true
}

func portRange(host, proto string) (HostPort, bool) {
	if proto == "" {
		proto = "tcp"
	}
	from, to, ranged := strings.Cut(host, "-")
	if !ranged {
		to = from
	}
	a, errA := strconv.Atoi(from)
	b, errB := strconv.Atoi(to)
	ok := errA == nil && errB == nil && a >= 1 && a <= b && b <= 65535 && (proto == "tcp" || proto == "udp")
	return HostPort{From: a, To: b, Protocol: proto}, ok
}

// Loopback tells whether the ports are bound to a loopback address, which only the host itself reaches.
func (b HostBinding) Loopback() bool { return isLoopback(b.IP) }
