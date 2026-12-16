package tui

import "github.com/castrowithcee/qatlas-host/internal/control"

// notUpdatedCount is how many images the update of the checked stack leaves alone.
func notUpdatedCount(rep control.StackReport) int {
	for _, f := range rep.Functions {
		if f.Function == "update" {
			return len(f.NotUpdated)
		}
	}
	return 0
}

// patchCount is how many images of the checked stack have a patch or a newer image available.
func patchCount(rep control.StackReport) int {
	n := 0
	for _, f := range rep.Functions {
		for _, u := range f.NotUpdated {
			if f.Function == "update" && (u.Patch != "" || u.Newer) {
				n++
			}
		}
	}
	return n
}

// addCheck takes the errors, the warnings and the images left alone from the check of the stack; hints count as
// no finding.
func (r *stackRow) addCheck(rep control.StackReport) {
	r.notUpdated = notUpdatedCount(rep)
	r.patches = patchCount(rep)
	for _, f := range rep.Findings {
		switch f.Severity {
		case "error":
			r.errors++
		case severityHint:
		default:
			r.warnings++
			if f.Rule == ruleLimitNear {
				r.limitNear++
			}
		}
	}
}
