package stackcheck

import (
	"fmt"
	"strings"
)

// The rule IDs of a stack whose join to the proxy network does not hold on the engine.
const (
	RuleJoinNotConnected = "proxy-network-not-connected"
	RuleJoinNetworkGone  = "proxy-network-missing"
	RuleJoinProblem      = "proxy-network-problem"
)

// NetworkJoin is what the engine and the join file say about a stack with a join to its proxy network. A
// stack without a join has none. Problem is the reason the join of a service cannot be used (service gone or
// unable to join), for each such service; the others join all the same. NetworkMissing says a joined service
// runs while the engine lacks the network; NotConnected lists the running containers of joined services that
// are not attached to it.
type NetworkJoin struct {
	Network        string
	File           string // path of qhost's file; empty when the compose files hold the join
	Problem        string
	NetworkMissing bool
	NotConnected   []string
}

// JoinNetworks gives Check the join facts by stack name. Check only reads the map; the caller asks the engine.
func JoinNetworks(by map[string]NetworkJoin) Option { return func(o *options) { o.joins = by } }

func joinFindings(stack string, j NetworkJoin) []Finding {
	where := "the compose files of the stack"
	if j.File != "" {
		where = "the file " + j.File
	}
	handHint := "Likely cause: the stack was started by hand with 'docker compose up' and without the file of qhost. "
	var out []Finding
	add := func(rule, cause, fix string) {
		out = append(out, Finding{Stack: stack, Rule: rule, Severity: SeverityWarning, Cause: cause, Fix: fix})
	}
	if j.Problem != "" {
		add(RuleJoinProblem, fmt.Sprintf("the stack should share the network %s with the reverse proxy, but a join in %s cannot be used: %s, so qhost does not pass it and that service is not reachable through the proxy", j.Network, where, j.Problem),
			"Choose a service that can join with 'qhost stack network join "+stack+" <service>', or end that join with 'qhost stack network leave "+stack+" <service>'.")
	}
	switch {
	case j.NetworkMissing:
		add(RuleJoinNetworkGone, fmt.Sprintf("the network %s that connects the reverse proxy and this stack does not exist on the engine, so the app is not reachable through the proxy. %sThe join is kept in %s.", j.Network, handHint, where),
			"Run 'qhost stack deploy "+stack+"'; it creates the network and starts the stack with the join.")
	case len(j.NotConnected) > 0:
		add(RuleJoinNotConnected, fmt.Sprintf("the running container(s) %s of this stack are not connected to the network %s, so the proxy cannot reach them. %sThe join is kept in %s.", strings.Join(j.NotConnected, ", "), j.Network, handHint, where),
			"Run 'qhost stack deploy "+stack+"'; it recreates the container(s) with the join.")
	}
	return out
}
