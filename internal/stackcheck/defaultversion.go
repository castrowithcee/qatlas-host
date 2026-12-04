package stackcheck

import (
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// hints are the findings that only suggest something: the content check and the default versions.
func hints(s stacks.Stack) []Finding {
	return slices.Concat(contentHints(s), calendarLineHints(s), defaultVersionHints(s), groupHints(s))
}

// defaultVersionHints names each version variable that .env does not set and the update now takes up: the
// version comes from a default in the compose file, and the first update adds the variable to .env. A hint, not
// a finding: nothing is wrong, but an existing host updates an image it left alone before. Nothing is said when
// updates are off, when secrets.env sets the variable or when its value is not a version to compare.
func defaultVersionHints(s stacks.Stack) []Finding {
	secretKeys, _, _ := stacks.SecretKeys(s.Dir) // an unreadable file is a finding of its own
	if s.Err != nil || s.EnvErr != nil || s.UpdateMode() == stacks.ModeNone {
		return nil
	}
	_, floating := findingProblems(s, nil)
	var out []Finding
	var seen []string
	for _, img := range s.Images {
		if img.Source != stacks.SourceDefault || floating[img.Service] || !isComplete(img.Value) ||
			slices.Contains(secretKeys, img.Var) || slices.Contains(seen, img.Var) {
			continue
		}
		seen = append(seen, img.Var)
		what := fmt.Sprintf("variable %s=%s:%s", img.Var, img.Image, img.Value)
		if !img.Whole {
			what = fmt.Sprintf("variable %s=%s", img.Var, img.Value)
		}
		if img.Origin == stacks.OriginEnvironment {
			what += fmt.Sprintf(" (in the environment of service %s)", img.Service)
		}
		out = append(out, Finding{Stack: s.Name, Rule: RuleDefaultVersion, Severity: SeverityHint,
			Cause: fmt.Sprintf("%s comes only from a default in the compose file, so an update adds it to .env with the new version and leaves the compose file unchanged", what),
			Fix:   "No change needed. To keep this version, switch off updates in the stack settings."})
	}
	return out
}
