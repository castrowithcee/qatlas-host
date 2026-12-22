package hostfirewall

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// FirewalldObject is a zone or a policy of firewalld as firewall-cmd lists it: for every line the values behind its
// name, such as Items["ports"], a rich rule or a port forwarding as one value.
type FirewalldObject struct {
	Name  string
	Items map[string][]string
}

// FirewalldZones lists every zone, from the running firewall or, with permanent, from the configuration firewalld loads
// when it starts.
func FirewalldZones(ctx context.Context, env Env, permanent bool) ([]FirewalldObject, error) {
	return listFirewalld(ctx, env, permanent, "--list-all-zones")
}

// FirewalldPolicies lists every policy, like FirewalldZones.
func FirewalldPolicies(ctx context.Context, env Env, permanent bool) ([]FirewalldObject, error) {
	return listFirewalld(ctx, env, permanent, "--list-all-policies")
}

func listFirewalld(ctx context.Context, env Env, permanent bool, args ...string) ([]FirewalldObject, error) {
	if permanent {
		args = append([]string{"--permanent"}, args...)
	}
	out, err := env.Run(ctx, FirewallCmd, args...)
	if err != nil {
		return nil, fmt.Errorf("firewall-cmd %s: %w", strings.Join(args, " "), err)
	}
	return parseFirewalldList(string(out)), nil
}

// parseFirewalldList reads what firewall-cmd prints: a zone or policy at the start of a line, "  name: values" below it
// and the values that need a line of their own behind a tab.
func parseFirewalldList(out string) []FirewalldObject {
	var objs []FirewalldObject
	key := ""
	for _, line := range strings.Split(out, "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			name, _, _ := strings.Cut(text, " ")
			objs, key = append(objs, FirewalldObject{Name: name, Items: map[string][]string{}}), ""
			continue
		}
		if len(objs) == 0 {
			continue
		}
		items := objs[len(objs)-1].Items
		if line[0] == '\t' {
			items[key] = append(items[key], text)
			continue
		}
		name, values, _ := strings.Cut(text, ":")
		key = name
		items[key] = strings.Fields(values)
	}
	return objs
}

// FindFirewalld returns the zone or policy with the name.
func FindFirewalld(objs []FirewalldObject, name string) (FirewalldObject, bool) {
	i := slices.IndexFunc(objs, func(o FirewalldObject) bool { return o.Name == name })
	if i < 0 {
		return FirewalldObject{}, false
	}
	return objs[i], true
}

// FirewalldZoneOf returns the zone that names the interface, empty when none does and the default zone decides.
func FirewalldZoneOf(zones []FirewalldObject, iface string) string {
	for _, z := range zones {
		if slices.Contains(z.Items["interfaces"], iface) {
			return z.Name
		}
	}
	return ""
}

// FirewalldInRange says a range of ports in the list, such as "6000-6010/udp", holds the port. firewalld then adds no
// port of its own, and removing the port would split the range.
func FirewalldInRange(ports []string, port int, proto string) bool {
	return FirewalldRangeOf(ports, port, proto) != ""
}

// FirewalldRangeOf returns the range of ports in the list that holds the port, empty when none does.
func FirewalldRangeOf(ports []string, port int, proto string) string {
	i := slices.IndexFunc(ports, func(p string) bool {
		span, pr, _ := strings.Cut(p, "/")
		lo, hi, ranged := strings.Cut(span, "-")
		a, errA := strconv.Atoi(lo)
		b, errB := strconv.Atoi(hi)
		return ranged && pr == proto && errA == nil && errB == nil && a <= port && port <= b
	})
	if i < 0 {
		return ""
	}
	return ports[i]
}
