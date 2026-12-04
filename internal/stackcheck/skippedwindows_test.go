package stackcheck

import (
	"context"
	"strings"
	"testing"
)

func windowSkipFindingsOf(t *testing.T, s SkippedWindows) []Finding {
	t.Helper()
	rep, err := Check(context.Background(), load(t, demoFiles()), fakeGit{}, false, WindowSkips(map[string]SkippedWindows{"demo-stack": s}))
	if err != nil {
		t.Fatal(err)
	}
	var got []Finding
	for _, f := range rep[0].Findings {
		if f.Rule == RuleWindowSkipped {
			got = append(got, f)
		}
	}
	return got
}

func TestWindowSkippedWarnsFromTheSecondWindowInARowWithReasonAndFix(t *testing.T) {
	if got := windowSkipFindingsOf(t, SkippedWindows{InRow: 1, Reason: "demo reason"}); len(got) != 0 {
		t.Fatalf("one skipped window must not warn: %+v", got)
	}
	got := windowSkipFindingsOf(t, SkippedWindows{InRow: 2, Reason: "demo reason"})
	if len(got) != 1 || got[0].Severity != SeverityWarning || !strings.Contains(got[0].Cause, "demo reason") ||
		!strings.Contains(got[0].Fix, "qhost stack updates demo-stack --refresh") {
		t.Fatalf("findings = %+v", got)
	}
}
