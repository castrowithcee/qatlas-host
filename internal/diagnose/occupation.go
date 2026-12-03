package diagnose

import "github.com/castrowithcee/qatlas-host/internal/control"

// occupation is the part of a state line that says what holds the stack: a run in progress, other work, or nothing.
func occupation(s control.StackStatus) string {
	out := ""
	if s.ActiveRun != "" {
		out += ", active run " + s.ActiveRun
	}
	if s.Busy != "" {
		out += ", busy " + s.Busy
	}
	return out
}
