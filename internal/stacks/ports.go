package stacks

import (
	"bytes"
	"net"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ServicePorts are the container ports the compose files give one service. Expose and Published are sorted
// container ports (tcp); a port with a variable or a range is left out, as its value is not known here.
type ServicePorts struct {
	Service string
	// Image is the repository of the service image without tag, digest and variable; empty if it is a variable
	// as a whole.
	Image string
	// Expose are the ports of expose, Published the container side of ports.
	Expose, Published []int
	// Host are the sorted host ports that ports publishes (tcp); a port with a variable or a range, and an
	// entry without a host port, are left out.
	Host []int
	// Reachable are the sorted ports of Host that are not bound to a loopback address; only these are reachable
	// from outside the host.
	Reachable []int
}

// All returns every port of the service, sorted and without duplicates.
func (p ServicePorts) All() []int {
	set := map[int]bool{}
	for _, l := range [][]int{p.Expose, p.Published} {
		for _, n := range l {
			set[n] = true
		}
	}
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

// readServicePorts returns the services of the compose files, sorted by name, that have a port or an image. A
// later file adds to the ports of an earlier one, as Compose merges these lists, and overrides the image. A
// file that cannot be read or parsed adds nothing.
func readServicePorts(dir string, files []string) []ServicePorts {
	by := map[string]*ServicePorts{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			continue
		}
		var doc struct {
			Services map[string]struct {
				Image  string `yaml:"image"`
				Expose []any  `yaml:"expose"`
				Ports  []any  `yaml:"ports"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
			continue
		}
		for name, svc := range doc.Services {
			p := by[name]
			if p == nil {
				p = &ServicePorts{Service: name}
				by[name] = p
			}
			if svc.Image != "" {
				p.Image = imageRepository(svc.Image)
			}
			for _, e := range svc.Expose {
				if n, ok := singlePort(e); ok {
					p.Expose = appendPort(p.Expose, n)
				}
			}
			for _, e := range svc.Ports {
				if n, ok := publishedTarget(e); ok {
					p.Published = appendPort(p.Published, n)
				}
				if n, ok := publishedHost(e); ok {
					p.Host = appendPort(p.Host, n)
					if !publishedLoopback(e) {
						p.Reachable = appendPort(p.Reachable, n)
					}
				}
			}
		}
	}
	out := make([]ServicePorts, 0, len(by))
	for _, p := range by {
		sort.Ints(p.Expose)
		sort.Ints(p.Published)
		sort.Ints(p.Host)
		sort.Ints(p.Reachable)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Service < out[j].Service })
	return out
}

func appendPort(l []int, n int) []int {
	for _, have := range l {
		if have == n {
			return l
		}
	}
	return append(l, n)
}

// imageRepository cuts tag and digest off an image reference; a reference with a variable in the repository
// part gives "".
func imageRepository(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	if strings.Contains(ref, "$") {
		return ""
	}
	return ref
}

// singlePort reads one port number, with an optional /tcp; udp, ranges and variables give false.
func singlePort(v any) (int, bool) {
	var s string
	switch t := v.(type) {
	case int:
		s = strconv.Itoa(t)
	case string:
		s = t
	default:
		return 0, false
	}
	s, proto, _ := strings.Cut(s, "/")
	if proto != "" && proto != "tcp" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 65535
}

// publishedTarget reads the container port of one entry of ports, in short or long syntax.
func publishedTarget(v any) (int, bool) {
	switch t := v.(type) {
	case string:
		spec, proto, _ := strings.Cut(t, "/")
		if proto != "" && proto != "tcp" {
			return 0, false
		}
		return singlePort(spec[strings.LastIndex(spec, ":")+1:])
	case map[string]any:
		if p, ok := t["protocol"].(string); ok && p != "tcp" {
			return 0, false
		}
		return singlePort(t["target"])
	}
	return singlePort(v)
}

// publishedHost reads the host port of one entry of ports, in short or long syntax: [ip:]host:container or the
// members published and target; an entry that names no host port gives false.
func publishedHost(v any) (int, bool) {
	switch t := v.(type) {
	case string:
		spec, proto, _ := strings.Cut(t, "/")
		if proto != "" && proto != "tcp" {
			return 0, false
		}
		parts := strings.Split(spec, ":")
		if len(parts) < 2 {
			return 0, false
		}
		return singlePort(parts[len(parts)-2])
	case map[string]any:
		if p, ok := t["protocol"].(string); ok && p != "tcp" {
			return 0, false
		}
		return singlePort(t["published"])
	}
	return 0, false
}

// publishedLoopback tells whether one entry of ports binds its host port to a loopback address only: [ip:]host:
// container with an ip, or the member host_ip. An entry without an address binds every address.
func publishedLoopback(v any) bool {
	var ip string
	switch t := v.(type) {
	case string:
		spec, _, _ := strings.Cut(t, "/")
		if parts := strings.Split(spec, ":"); len(parts) > 2 {
			ip = strings.Join(parts[:len(parts)-2], ":")
		}
	case map[string]any:
		ip, _ = t["host_ip"].(string)
	}
	return isLoopback(ip)
}

func isLoopback(ip string) bool {
	ip = strings.Trim(ip, "[]")
	return ip == "localhost" || net.ParseIP(ip).IsLoopback()
}
