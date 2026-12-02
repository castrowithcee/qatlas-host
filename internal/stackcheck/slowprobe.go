package stackcheck

import (
	"fmt"
	"time"
)

// RuleSlowFirstProbe is the rule ID of a running container whose healthcheck first probes late.
const RuleSlowFirstProbe = "slow-first-probe"

// SlowProbe is a running container of a stack whose healthcheck runs its first probe later than a run
// waits by default. Container is the service or container name.
type SlowProbe struct {
	Container string
	Delay     time.Duration
}

// SlowProbes gives Check the running containers with a late first probe, by stack name. Check only reads the
// list; the caller finds the containers.
func SlowProbes(by map[string][]SlowProbe) Option { return func(o *options) { o.slowProbes = by } }

func slowProbeFindings(stack string, probes []SlowProbe) []Finding {
	var out []Finding
	for _, p := range probes {
		out = append(out, Finding{Stack: stack, Rule: RuleSlowFirstProbe, Severity: SeverityWarning,
			Cause: fmt.Sprintf("the healthcheck of container %s runs its first probe %s after the start, so the container reports starting until then and a deploy waits that long for it", p.Container, p.Delay),
			Fix:   "Set healthcheck.start_interval or a shorter healthcheck.interval in the compose file."})
	}
	return out
}
