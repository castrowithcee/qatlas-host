package stackcheck

import "github.com/castrowithcee/qatlas-host/internal/stacks"

// healthFindings warns when the stack has no HTTP check and every healthcheck its compose files define only
// tests that something answers. A service without a healthcheck of its own does not count: its image may
// define one, which cannot be read without Docker.
func healthFindings(s stacks.Stack) []Finding {
	if s.Err != nil || len(s.Healthchecks) == 0 || (s.Rules != nil && s.Rules.Check.HTTP != nil) {
		return nil
	}
	for _, h := range s.Healthchecks {
		if !h.ReachabilityOnly {
			return nil
		}
	}
	return []Finding{{Stack: s.Name, Rule: RuleWeakHealthcheck, Severity: SeverityWarning,
		Cause: "every healthcheck in the compose files only tests that something answers, so a deploy counts as healthy while the stack serves an error page or a migration is still running; a healthcheck from an image is not checked, as qhost reads no image",
		Fix:   "Set check.http with a url and contains in the stack settings (qhost help stack-settings) so that the deploy waits for text of a working page, or let the healthcheck test the content."}}
}

// contentHints suggests an HTTP check for a stack that has a port, no HTTP check and no healthcheck of its
// compose files that tests what the application answers. It is a hint, not a finding: the stack works as it is.
// Like healthFindings it cannot see a healthcheck that only the image defines.
func contentHints(s stacks.Stack) []Finding {
	if s.Err != nil || (s.Rules != nil && s.Rules.Check.HTTP != nil) {
		return nil
	}
	for _, h := range s.Healthchecks {
		if !h.ReachabilityOnly {
			return nil
		}
	}
	for _, p := range s.Ports {
		if len(p.All()) > 0 {
			return []Finding{{Stack: s.Name, Rule: RuleNoContentCheck, Severity: SeverityHint,
				Cause: "the stack has a port, but nothing tests what the application answers, so a deploy counts as healthy as soon as the containers run, also while the application is still starting or migrating",
				Fix:   "Run 'qhost stack check " + s.Name + " --suggest' for a proposal, then set check.http in the stack settings (qhost help stack-settings), or let a healthcheck test the content."}}
		}
	}
	return nil
}

// probeFindings are the findings about what decides that a run is ready: the healthchecks and the HTTP check.
func probeFindings(s stacks.Stack, o options) []Finding {
	te := stacks.UnmetHTTPTarget(s, o.rootless)
	if te == nil {
		return healthFindings(s)
	}
	return append(healthFindings(s), Finding{Stack: s.Name, Rule: RuleUnmetHTTPTarget, Severity: SeverityWarning,
		Cause: te.Error() + "; " + stacks.HTTPTargetConsequence,
		Fix:   "Add the service and publish the port in the compose files, or correct check.http in the stack settings (qhost help stack-settings)."})
}
