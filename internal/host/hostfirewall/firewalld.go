package hostfirewall

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FirewallCmd is the command line client of firewalld. It asks the firewalld daemon over D-Bus, a local socket, and
// opens no network connection itself.
const FirewallCmd = "firewall-cmd"

// FirewalldLeads says firewalld leads the firewall and qhost may lead it: firewalld runs, ufw is not turned on and
// Plesk does not lead the firewall, the same order as the report of qhost host firewall uses.
func FirewalldLeads(ctx context.Context, env Env) bool {
	return !PleskLeads(env.FS) && !UFWEnabled(ctx, env) && ServiceActive(ctx, env, "firewalld")
}

var zoneName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_+.-]{0,63}$`)

// ValidZone says name can be the name of a zone of firewalld; it never starts with a dash.
func ValidZone(name string) bool { return zoneName.MatchString(name) }

// FirewalldDefaultZone asks firewalld for its default zone, the zone of every network interface that no other zone
// names. qhost opens and closes ports there.
func FirewalldDefaultZone(ctx context.Context, env Env) (string, error) {
	out, err := env.Run(ctx, FirewallCmd, "--get-default-zone")
	if err != nil {
		return "", fmt.Errorf("firewall-cmd --get-default-zone: %w", err)
	}
	zone := strings.TrimSpace(string(out))
	if !ValidZone(zone) {
		return "", fmt.Errorf("firewalld names no usable default zone (%q)", zone)
	}
	return zone, nil
}

// FirewalldPorts lists the ports of a zone, such as "8080/tcp" or "6000-6010/udp", from the running firewall or, with
// permanent, from the configuration firewalld loads when it starts.
func FirewalldPorts(ctx context.Context, env Env, zone string, permanent bool) ([]string, error) {
	args := []string{"--zone=" + zone, "--list-ports"}
	if permanent {
		args = append([]string{"--permanent"}, args...)
	}
	out, err := env.Run(ctx, FirewallCmd, args...)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd %s: %w", strings.Join(args, " "), err)
	}
	return strings.Fields(string(out)), nil
}

// FirewalldRichRules lists the rich rules of a zone as firewalld writes them, one per line, from the running firewall
// or, with permanent, from the configuration firewalld loads when it starts.
func FirewalldRichRules(ctx context.Context, env Env, zone string, permanent bool) ([]string, error) {
	args := []string{"--zone=" + zone, "--list-rich-rules"}
	if permanent {
		args = append([]string{"--permanent"}, args...)
	}
	out, err := env.Run(ctx, FirewallCmd, args...)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd %s: %w", strings.Join(args, " "), err)
	}
	var rules []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			rules = append(rules, l)
		}
	}
	return rules, nil
}

// FirewalldOpenPorts reduces the ports of a zone to the single tcp and udp ports, with the reasons kept in
// ReasonsFile, like OpenPorts for ufw. Ranges and other protocols are left out. The ports that a service of the zone
// opens, such as ssh, are not in the list.
func FirewalldOpenPorts(ports []string, reasons []PortReason) []OpenPort {
	var out []OpenPort
	seen := map[string]bool{}
	for _, p := range ports {
		n, proto, ok := FirewalldPort(p)
		if !ok || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, OpenPort{Port: n, Protocol: proto, Reason: ReasonOf(reasons, proto, n)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Protocol < out[j].Protocol
	})
	return out
}

// FirewalldPort reads one single port of firewalld such as "8080/tcp"; ok is false for a range or another protocol.
func FirewalldPort(s string) (int, string, bool) {
	num, proto, _ := strings.Cut(s, "/")
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != num || (proto != "tcp" && proto != "udp") {
		return 0, "", false
	}
	return n, proto, true
}

// FirewalldServices lists the services of a zone, such as ssh, from the running firewall or, with permanent, from the
// configuration firewalld loads when it starts.
func FirewalldServices(ctx context.Context, env Env, zone string, permanent bool) ([]string, error) {
	args := []string{"--zone=" + zone, "--list-services"}
	if permanent {
		args = append([]string{"--permanent"}, args...)
	}
	out, err := env.Run(ctx, FirewallCmd, args...)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd %s: %w", strings.Join(args, " "), err)
	}
	return strings.Fields(string(out)), nil
}

// FirewalldServiceInfo lists what a service opens: its ports, its protocols and the services it includes.
func FirewalldServiceInfo(ctx context.Context, env Env, service string) (ports, protocols, includes []string, err error) {
	if !serviceName.MatchString(service) {
		return nil, nil, nil, fmt.Errorf("%q is no service of firewalld", service)
	}
	info, err := env.Run(ctx, FirewallCmd, "--info-service="+service)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("firewall-cmd --info-service: %w", err)
	}
	for _, line := range strings.Split(string(info), "\n") {
		name, values, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch name {
		case "ports":
			ports = strings.Fields(values)
		case "protocols":
			protocols = strings.Fields(values)
		case "includes":
			includes = strings.Fields(values)
		}
	}
	return ports, protocols, includes, nil
}

// FirewalldServicePorts lists the ports a service opens.
func FirewalldServicePorts(ctx context.Context, env Env, service string) ([]string, error) {
	if !serviceName.MatchString(service) {
		return nil, fmt.Errorf("%q is no service of firewalld", service)
	}
	info, err := env.Run(ctx, FirewallCmd, "--info-service="+service)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd --info-service: %w", err)
	}
	for _, line := range strings.Split(string(info), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ports:"); ok {
			return strings.Fields(v), nil
		}
	}
	return nil, nil
}

// FirewalldLetsIn says the running zone lets everyone in on a tcp port: a port or range of the zone, or a port of a
// service of the zone. Rich rules are not read, so a port they alone open counts as closed.
func FirewalldLetsIn(ctx context.Context, env Env, zone string, port int) (bool, error) {
	ports, err := FirewalldPorts(ctx, env, zone, false)
	if err != nil {
		return false, err
	}
	services, err := FirewalldServices(ctx, env, zone, false)
	if err != nil {
		return false, err
	}
	for _, s := range services {
		if more, err := FirewalldServicePorts(ctx, env, s); err == nil {
			ports = append(ports, more...)
		}
	}
	for _, p := range ports {
		span, proto, _ := strings.Cut(p, "/")
		lo, hi, _ := strings.Cut(span, "-")
		if hi == "" {
			hi = lo
		}
		a, errA := strconv.Atoi(lo)
		b, errB := strconv.Atoi(hi)
		if proto == "tcp" && errA == nil && errB == nil && a <= port && port <= b {
			return true, nil
		}
	}
	return false, nil
}

var serviceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
