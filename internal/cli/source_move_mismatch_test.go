package cli

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestPreviewMismatchNamesTheFieldsAndNeverTheValues(t *testing.T) {
	ok := func() *moveRun {
		return &moveRun{res: control.SourceMoveResult{Project: "demoproj", PlannedFiles: []string{"compose.yaml"}},
			project: "demoproj", into: "/srv/demo-stacks", folder: "demoproj", target: "/srv/demo-stacks/demoproj"}
	}
	if got := ok().previewMismatch(); got != "" {
		t.Fatalf("matching preview = %q", got)
	}
	m := ok()
	m.project = "otherproj"
	m.res.PlannedFiles = nil
	if got := m.previewMismatch(); got != "project, planned files" {
		t.Fatalf("mismatch = %q", got)
	}
	m = ok()
	m.target = "/srv/demo-stacks/elsewhere"
	if got := m.previewMismatch(); got != "target" {
		t.Fatalf("mismatch = %q", got)
	}
}
