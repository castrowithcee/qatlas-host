package stackcheck

import (
	"context"
	"testing"
)

// A container near a limit is a warning for each resource, a container without a limit a hint for the container,
// and neither makes the stack undeployable.
func TestResourceLimitFindings(t *testing.T) {
	limits := Limits(map[string]ResourceLimits{"demo-stack": {
		Near:    []LimitHint{{Container: "app", Cause: "memory near", Fix: "raise memory"}, {Container: "app", Cause: "processes near", Fix: "raise processes"}},
		Missing: []LimitHint{{Container: "db", Cause: "db has no limit", Fix: "set one"}},
	}})
	reps, err := Check(context.Background(), load(t, demoFiles()), fakeGit{}, false, limits)
	if err != nil {
		t.Fatal(err)
	}
	r := reps[0]
	var near, missing []Finding
	for _, f := range r.Findings {
		switch f.Rule {
		case RuleResourceLimitNear:
			near = append(near, f)
		case RuleResourceLimitMissing:
			missing = append(missing, f)
		}
	}
	if len(near) != 2 || near[0].Severity != SeverityWarning || near[0].Fix == "" {
		t.Errorf("near = %+v", near)
	}
	if len(missing) != 1 || missing[0].Severity != SeverityHint || missing[0].Cause != "db has no limit" {
		t.Errorf("missing = %+v", missing)
	}
	if r.Problems() != 2 {
		t.Errorf("problems = %d, want the two warnings only", r.Problems())
	}
	for _, f := range r.Functions {
		if f.Name == "deploy" && !f.Works {
			t.Errorf("deploy does not work: %+v", f)
		}
	}
}

func TestMissingLimitAloneIsNoProblem(t *testing.T) {
	limits := Limits(map[string]ResourceLimits{"demo-stack": {Missing: []LimitHint{{Container: "db"}}}})
	reps, err := Check(context.Background(), load(t, demoFiles()), fakeGit{}, false, limits)
	if err != nil || reps[0].Problems() != 0 {
		t.Fatalf("problems = %d, %v", reps[0].Problems(), err)
	}
}
