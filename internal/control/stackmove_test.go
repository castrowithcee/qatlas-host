package control

import "testing"

func TestStackMoveVerdicts(t *testing.T) {
	cond := StackMoveIssue{Code: StackMoveRootStack, Condition: StackMoveIntoExisting}
	hard := StackMoveIssue{Code: StackMoveRecipe}
	for _, c := range []struct {
		name             string
		res              StackMoveCheckResult
		export, existing bool
	}{
		{"clear", StackMoveCheckResult{}, true, true},
		{"conditional block", StackMoveCheckResult{Blocks: []StackMoveIssue{cond}}, true, false},
		{"unconditional block", StackMoveCheckResult{Blocks: []StackMoveIssue{hard}}, false, false},
		{"unchecked part without a block hidden", StackMoveCheckResult{NotChecked: []StackMoveUnchecked{{What: "images"}}}, true, true},
		{"unchecked part that may hide a block", StackMoveCheckResult{NotChecked: []StackMoveUnchecked{{What: "run-active", Blocker: true}}}, false, false},
	} {
		if c.res.CanExport() != c.export || c.res.CanImportIntoExisting() != c.existing {
			t.Errorf("%s: export %v, existing %v", c.name, c.res.CanExport(), c.res.CanImportIntoExisting())
		}
	}
}
