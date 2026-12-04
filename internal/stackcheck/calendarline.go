package stackcheck

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// isCalendarVersion reports a value that starts with YEAR.MONTH, a four digit year from 2000 to 2099 and a
// month from 1 to 12. Two digit years are not matched: 26.09.1 cannot be told from SemVer such as 24.11.1.
func isCalendarVersion(v string) bool {
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) < 2 || len(parts[0]) != 4 {
		return false
	}
	y, errY := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	return errY == nil && errM == nil && y >= 2000 && y <= 2099 && m >= 1 && m <= 12
}

// calendarLineHints points out a version variable that looks like a calendar version and has no update.line
// entry: many such apps must pass every release line, which the default line major skips. An explicit entry,
// also major, silences it. It is a hint: the stack works as it is.
func calendarLineHints(s stacks.Stack) []Finding {
	if s.Err != nil || s.Rules == nil || s.Rules.Update.Mode == stacks.ModeNone {
		return nil
	}
	var out []Finding
	seen := map[string]bool{}
	for _, img := range s.Images {
		if seen[img.Var] || !isCalendarVersion(img.Value) {
			continue
		}
		seen[img.Var] = true
		if _, set := s.Rules.Update.Line[img.Var]; set {
			continue
		}
		out = append(out, Finding{Stack: s.Name, Rule: RuleCalendarVersionLine, Severity: SeverityHint,
			Cause: fmt.Sprintf("%s is %s, which looks like a calendar version, and has no update.line entry: with the default line major an update can skip release lines, which an app that must pass every line does not survive", img.Var, img.Value),
			Fix:   fmt.Sprintf("Set update.line.%s: minor in the stack settings (qhost help stack-settings) if the app must not skip a line, or set update.line.%s: major to confirm the default and silence this hint.", img.Var, img.Var)})
	}
	return out
}
