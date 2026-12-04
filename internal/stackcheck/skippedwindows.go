package stackcheck

import "fmt"

// RuleWindowSkipped is the rule ID of a stack that the maintenance window skipped several times in a row.
const RuleWindowSkipped = "window-skipped"

// MinSkippedWindows is the number of windows in a row that skipped a stack from which Check warns.
const MinSkippedWindows = 2

// SkippedWindows is what the last maintenance windows did with a stack: how many in a row skipped it, and
// the reason of the last one (redacted, may be empty).
type SkippedWindows struct {
	InRow  int
	Reason string
}

// WindowSkips gives Check the skipped windows by stack name. Check only reads the map.
func WindowSkips(by map[string]SkippedWindows) Option { return func(o *options) { o.windowSkips = by } }

func windowSkipFindings(stack string, s SkippedWindows) []Finding {
	if s.InRow < MinSkippedWindows {
		return nil
	}
	cause := fmt.Sprintf("the last %d maintenance windows in a row skipped the stack, so it gets no updates", s.InRow)
	if s.Reason != "" {
		cause += "; reason of the last window: " + s.Reason
	}
	return []Finding{{Stack: stack, Rule: RuleWindowSkipped, Severity: SeverityWarning, Cause: cause,
		Fix: "Run 'qhost stack updates " + stack + " --refresh' to check the registries, and remove the reason named above."}}
}
