package diagnose

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stops tells whether the stack was stopped, through qhost or outside it.
func stops(s control.StackStatus) string {
	if s.Stopped != nil {
		return "  stopped\n"
	}
	if o := s.StoppedOutside; o != nil {
		return fmt.Sprintf("  stopped outside qhost: %d container(s), whole stack %t\n", len(o.Containers), o.Whole)
	}
	return ""
}
