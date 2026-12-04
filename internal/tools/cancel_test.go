package tools

import (
	"slices"
	"testing"
)

func TestCancelIsAChangeOfAStackOnTheCommandLine(t *testing.T) {
	e, ok := Lookup("cancel")
	if !ok || e.Class != ClassChange || e.Scope != ScopeStack || e.Exec != ExecDeployService || e.Command != "cancel" ||
		!slices.Equal(e.CLI, []string{"stack cancel"}) {
		t.Fatalf("entry = %+v, %v", e, ok)
	}
}
