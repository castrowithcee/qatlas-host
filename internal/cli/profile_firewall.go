package cli

import (
	"cmp"
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// lookAtFirewall gives the comparison of a profile what the report of qhost host firewall says.
func lookAtFirewall(ctx context.Context, env hostfirewall.Env) profilehost.FirewallSeen {
	r := firewall.Read(ctx, env, nil)
	seen := profilehost.FirewallSeen{Leads: string(r.Kind), ContainersOn: r.ContainerFirewall == firewall.ContainersOn}
	for _, p := range r.Ports {
		if p.Origin == firewall.OriginHost && p.Reach != firewall.ReachLocal {
			seen.Listening = append(seen.Listening, profilehost.Listener{Port: p.Port, Protocol: p.Protocol, Program: cmp.Or(p.Service, p.User)})
		}
	}
	return seen
}
