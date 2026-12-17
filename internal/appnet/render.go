package appnet

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// NetworkName is the external Docker network that joins the reverse proxy and the stack called stack, and
// nothing else.
func NetworkName(stack string) string { return routes.NetworkName(stack) }

// Alias is the name by which the proxy reaches service of stack inside the network of that stack.
func Alias(stack, service string) string { return routes.Alias(stack, service) }

// yamlKey writes s as a YAML mapping key, quoted where YAML would read it as something else.
func yamlKey(s string) string {
	b, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSpace(string(b))
}

// body is the YAML that joins services to the proxy network of the stack: the networks of each service and the
// external network. Compose merges the networks of a service over the files by name, so a service without
// networks of its own needs default named, or the join would replace the network it has implicitly; a service
// with networks of its own keeps them, and default must not be added to it. Each service takes its own Alias in
// the proxy network, so a route can name it without the risk of another stack's service of the same name.
func body(stack string, services []string, view stacks.NetworkView) string {
	net := NetworkName(stack)
	var b strings.Builder
	b.WriteString("services:\n")
	for _, service := range services {
		fmt.Fprintf(&b, "  %s:\n    networks:\n", yamlKey(service))
		if len(view.Services[service].Networks) == 0 {
			b.WriteString("      default: {}\n")
		}
		fmt.Fprintf(&b, "      %s:\n        aliases:\n          - %s\n", yamlKey(net), yamlKey(Alias(stack, service)))
	}
	fmt.Fprintf(&b, "networks:\n  %s:\n    external: true\n", yamlKey(net))
	return b.String()
}

// Lines returns the YAML to put into the compose file of the stack so that services join the proxy network
// without the file qhost keeps. It fails for a service that cannot join, as Set does.
func Lines(st stacks.Stack, services ...string) (string, error) {
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return "", err
	}
	for _, service := range services {
		if err := joinable(st.Name, service, view); err != nil {
			return "", err
		}
	}
	return body(st.Name, services, view), nil
}

// joinableOf are the services of joins that can join now.
func joinableOf(stack string, joins []string, view stacks.NetworkView) []string {
	return slices.DeleteFunc(slices.Clone(joins), func(n string) bool { return joinable(stack, n, view) != nil })
}

// fileText is the content of the file qhost keeps for the joins: the format number, a note for readers and the
// body of the services that can join. One service gives format 1, byte for byte as every release wrote it;
// more give format 2, which also names the services that cannot join now, so that they stay recorded.
func fileText(stack string, joins []string, view stacks.NetworkView) []byte {
	note := "# Kept by qhost, not part of the stack's repository. It joins %s to the network %s that\n" +
		"# it shares with the reverse proxy, and docker compose gets it as its last file. Change it with qhost,\n" +
		"# not by hand: qhost rewrites it when the compose files change.\n"
	if len(joins) == 1 {
		return []byte(fmt.Sprintf(note+"%s: %d\n", "the service "+joins[0], NetworkName(stack), formatField, formatOne) + body(stack, joins, view))
	}
	keys := make([]string, len(joins))
	for i, j := range joins {
		keys[i] = yamlKey(j)
	}
	head := fmt.Sprintf(note+"%s: %d\n%s: [%s]\n", "the services "+strings.Join(joins, ", "), NetworkName(stack), formatField, fileFormat, joinsField, strings.Join(keys, ", "))
	return []byte(head + body(stack, joinableOf(stack, joins, view), view))
}

// joinable says why service cannot join the proxy network, or nil.
func joinable(stack, service string, view stacks.NetworkView) error {
	s, ok := view.Services[service]
	if !ok {
		names := view.ServiceNames()
		if len(names) == 0 {
			return fmt.Errorf("%w: the compose files of stack %s define no service, so there is nothing to join the network", ErrNotJoinable, stack)
		}
		return fmt.Errorf("%w: stack %s has no service %q in its compose files; its services are %s", ErrNotJoinable, stack, service, strings.Join(names, ", "))
	}
	switch {
	case s.Mode == "":
		return nil
	case s.Mode == "host":
		return fmt.Errorf("%w: service %s of stack %s uses network_mode: host, so it shares the network of the host and has no network of its own to put in the shared network. "+
			"Publish its port on the host (127.0.0.1) and let the proxy use that port instead", ErrNotJoinable, service, stack)
	case strings.HasPrefix(s.Mode, "service:") || strings.HasPrefix(s.Mode, "container:"):
		return fmt.Errorf("%w: service %s of stack %s uses network_mode: %s, so it shares the network of another container and has no network of its own. "+
			"Join the service whose network it shares instead, or give it its own network", ErrNotJoinable, service, stack, s.Mode)
	}
	return fmt.Errorf("%w: service %s of stack %s sets network_mode: %s, which Compose does not allow together with networks", ErrNotJoinable, service, stack, s.Mode)
}

// joinedServices returns the sorted services of the compose files that are members of the proxy network of
// the stack, as the files declare it: an external network with this name.
func joinedServices(stack string, view stacks.NetworkView) []string {
	net := NetworkName(stack)
	var out []string
	for _, name := range view.ServiceNames() {
		for _, k := range view.Services[name].Networks {
			if view.External[k] == net {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// Candidate is one service of the compose files of a stack as a choice for Set. Reason is empty when the
// service can join and says why it cannot otherwise.
type Candidate struct{ Service, Reason string }

// Candidates lists every service of the compose files of st, sorted, with the reason it cannot join.
func Candidates(st stacks.Stack) ([]Candidate, error) {
	if err := usable(st); err != nil {
		return nil, err
	}
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, name := range view.ServiceNames() {
		c := Candidate{Service: name}
		if err := joinable(st.Name, name, view); err != nil {
			c.Reason = strings.TrimPrefix(err.Error(), ErrNotJoinable.Error()+": ")
		}
		out = append(out, c)
	}
	return out, nil
}
