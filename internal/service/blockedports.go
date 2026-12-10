package service

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// blockedPorts are the host ports the stack publishes to the outside that the list does not open. It is empty unless
// the firewall is known to decide for containers: otherwise the port is not shut.
func blockedPorts(list hostfirewall.PortsList, st stacks.Stack) []int {
	if list.Containers != hostfirewall.ContainersOn {
		return nil
	}
	var out []int
	for _, p := range st.Ports {
		for _, n := range p.Reachable {
			open := slices.ContainsFunc(list.Ports, func(o hostfirewall.OpenPort) bool { return o.Port == n && o.Protocol == "tcp" })
			if !open && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return out
}
