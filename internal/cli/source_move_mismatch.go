package cli

import (
	"path/filepath"
	"strings"
)

// previewMismatch names the fields in which the preview does not describe the move that would run, never their
// values: the preview is the only thing the execution is bound to.
func (m *moveRun) previewMismatch() string {
	var fields []string
	if m.project == "" || m.project != m.res.Project {
		fields = append(fields, "project")
	}
	if len(m.res.PlannedFiles) == 0 {
		fields = append(fields, "planned files")
	}
	if m.target != filepath.Join(m.into, m.folder) {
		fields = append(fields, "target")
	}
	return strings.Join(fields, ", ")
}
