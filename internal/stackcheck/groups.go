package stackcheck

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// groupHints reports the update groups of the stack that no longer carry one version, and suggests a group for
// version variables of one image namespace that carry the same version and are in no group. Both need update
// settings. The first is a warning, the second a hint: the stack works as it is.
func groupHints(s stacks.Stack) []Finding {
	if s.Err != nil || s.Rules == nil || s.Rules.Update.Mode == stacks.ModeNone {
		return nil
	}
	var out []Finding
	for _, p := range stacks.GroupProblems(s.Rules, s.Images) {
		out = append(out, Finding{Stack: s.Name, Rule: RuleGroupVersionMismatch, Severity: SeverityWarning, Cause: p,
			Fix: "Set the variables of the group to one version in .env, or remove the group from the stack settings; until then the group is detected together but cannot move."})
	}
	return append(out, groupSuggestions(s)...)
}

// groupSuggestions names the variables that have the same version and whose images share a namespace, such as
// the registry host and owner, and that no group holds.
func groupSuggestions(s stacks.Stack) []Finding {
	type key struct{ namespace, version string }
	vars := map[key][]string{}
	for _, img := range s.Images {
		i := strings.LastIndex(img.Image, "/")
		if g, _ := s.Rules.Update.GroupOf(img.Var); g != "" || i <= 0 || !isComplete(img.Value) || img.Source == stacks.SourceUnset {
			continue
		}
		k := key{img.Image[:i], img.Value}
		if !slices.Contains(vars[k], img.Var) {
			vars[k] = append(vars[k], img.Var)
		}
	}
	var out []Finding
	for _, k := range slices.SortedFunc(maps.Keys(vars), func(a, b key) int { return strings.Compare(a.namespace+" "+a.version, b.namespace+" "+b.version) }) {
		if len(vars[k]) < 2 {
			continue
		}
		list := strings.Join(vars[k], ", ")
		out = append(out, Finding{Stack: s.Name, Rule: RuleSuggestVersionGroup, Severity: SeverityHint,
			Cause: fmt.Sprintf("%s all are %s and their images share the namespace %s, but they are in no update group: updated one by one they can run in different versions for a while, or stay apart when one fails", list, k.version, k.namespace),
			Fix:   fmt.Sprintf("If they belong together, set update.groups.<name>: [%s] in the stack settings (qhost help stack-settings) to detect them as one; otherwise ignore this hint.", strings.Join(vars[k], ", "))})
	}
	return out
}
