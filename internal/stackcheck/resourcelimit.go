package stackcheck

// The rule IDs of the limits of a running container. The first is a warning for each resource of a container, the
// second a hint for each container: most compose files set no limit, and a stack without one is not worse for a
// deploy, so the hint counts as neither error nor warning.
const (
	RuleResourceLimitNear    = "resource-limit-near"
	RuleResourceLimitMissing = "resource-limit-missing"
)

// LimitHint is a running container with the words of the finding about it; the caller finds the containers
// and writes the texts.
type LimitHint struct {
	Container, Cause, Fix string
}

// ResourceLimits are the findings about the limits of the running containers: Near has a resource at its limit,
// Missing a container without a limit for memory or processes.
type ResourceLimits struct {
	Near, Missing []LimitHint
}

// Limits gives Check the limits of the running containers, by stack name. Check only reads them.
func Limits(by map[string]ResourceLimits) Option { return func(o *options) { o.limits = by } }

func limitFindings(stack string, l ResourceLimits) []Finding {
	var out []Finding
	for _, h := range l.Near {
		out = append(out, Finding{Stack: stack, Rule: RuleResourceLimitNear, Severity: SeverityWarning, Cause: h.Cause, Fix: h.Fix})
	}
	for _, h := range l.Missing {
		out = append(out, Finding{Stack: stack, Rule: RuleResourceLimitMissing, Severity: SeverityHint, Cause: h.Cause, Fix: h.Fix})
	}
	return out
}
