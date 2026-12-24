package cli

import (
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// outsideState says since when containers of the stack are stopped outside qhost and how to start them.
func outsideState(stack string, o *control.OutsideStopInfo) string {
	state := "partly stopped outside qhost since "
	if o.Whole {
		state = "stopped outside qhost since "
	}
	return state + o.Since.UTC().Format(time.RFC3339) + "; start with 'qhost stack start " + stack + "'"
}

// outsideStatus is outsideState followed by the containers concerned.
func outsideStatus(stack string, o *control.OutsideStopInfo) string {
	names := make([]string, len(o.Containers))
	for i, c := range o.Containers {
		if names[i] = c.Name; names[i] == "" {
			names[i] = c.Service
		}
		if c.Removed {
			names[i] += " (removed)"
		}
	}
	return outsideState(stack, o) + "; containers: " + strings.Join(names, ", ")
}
