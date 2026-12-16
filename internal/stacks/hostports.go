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

// PublishedHostPorts lists the ports of the host the compose files of s publish on an address that is not a
// loopback one, sorted, with udp, ranges and the variables of .env resolved. complete is false when an entry or a
// file cannot be read, such as one with a variable without a value, or comes from a file that include or extends names: s may then publish any port.
func PublishedHostPorts(s Stack) (ports []HostPort, complete bool) {
	complete = s.Err == nil && s.EnvErr == nil
	for _, f := range s.ComposeFiles {
		var doc struct {
			Include  any `yaml:"include"`
			Services map[string]struct {
				Extends any   `yaml:"extends"`
				Ports   []any `yaml:"ports"`
			} `yaml:"services"`
		}
		data, err := readBounded(s.Dir, f)
		if err != nil || yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc) != nil {
			complete = false
			continue
		}
		complete = complete && doc.Include == nil
		for _, svc := range doc.Services {
			complete = complete && svc.Extends == nil
			for _, e := range svc.Ports {
				p, published, ok := hostPortOf(e, s.Env)
				switch {
				case !ok:
					complete = false
				case published && !slices.Contains(ports, p):
					ports = append(ports, p)
				}
			}
		}
	}
	slices.SortFunc(ports, func(a, b HostPort) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Protocol, b.Protocol))
	})
	return ports, complete
}

// hostPortOf reads one entry of ports in the short or long syntax. published is false for an entry that names no
// port of the host or binds a loopback address; ok is false for one that cannot be read.
func hostPortOf(v any, env map[string]string) (p HostPort, published, ok bool) {
	var ip, host, proto string
	switch t := v.(type) {
	case int:
		return p, false, true
	case string:
		ip, host, proto, ok = shortPort(t, env)
	case map[string]any:
		ip, host, proto, ok = longPort(t, env)
	}
	if !ok || host == "" || isLoopback(ip) {
		return p, false, ok
	}
	p, ok = portRange(host, proto)
	return p, ok, ok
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
