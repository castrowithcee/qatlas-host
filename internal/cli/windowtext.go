package cli

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// windowText is the result of the last maintenance window as one line: the result and its time, then the
// reason and, for a skip, the windows skipped in a row. A stack without a result has no text.
func windowText(w *control.WindowResultInfo) string {
	if w == nil || w.Result == "" {
		return ""
	}
	text := w.Result
	if !w.At.IsZero() {
		text += " at " + w.At.UTC().Format(time.RFC3339)
	}
	if w.Reason != "" {
		text += ": " + w.Reason
	}
	if w.SkippedInRow > 0 {
		unit := "windows"
		if w.SkippedInRow == 1 {
			unit = "window"
		}
		text += fmt.Sprintf(", %d %s in a row", w.SkippedInRow, unit)
	}
	return text
}

// lastWindowFields is the field of a stack that has a window result; a stack without one has none.
func lastWindowFields(p string, s control.StackStatus) []output.Field {
	if text := windowText(s.Window); text != "" {
		return []output.Field{{Name: p + "window", Value: text}}
	}
	return nil
}
