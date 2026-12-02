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
