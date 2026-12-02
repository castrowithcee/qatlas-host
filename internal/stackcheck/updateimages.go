package stackcheck

import (
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// findingProblems turns the image findings of the stack into the images an update leaves alone. floating names
// the services whose image has a floating tag, which is judged by that finding alone.
func findingProblems(s stacks.Stack) (skipped []problem, floating map[string]bool) {
	floating = map[string]bool{}
	for _, fd := range s.Findings {
		cause := fmt.Sprintf("service %s, image %s: %s", fd.Service, fd.Image, fd.Detail)
		switch fd.Kind {
		case stacks.FindingFixedTag, stacks.FindingDefaultImage:
			skipped = append(skipped, problem{cause, fixVersionVariable})
		case stacks.FindingFloatingTag:
			floating[fd.Service] = true
			skipped = append(skipped, problem{cause + ", so there is no version to compare",
				"Set the version in .env to a release with a MAJOR.MINOR.PATCH core such as 1.2.3; do not use latest or other floating tags."})
		}
	}
	return skipped, floating
}

// notUpdated names the first image the update leaves alone, in every update mode.
func notUpdated(skipped []problem) string {
	if len(skipped) == 0 {
		return ""
	}
	out := "; not updated: " + skipped[0].cause
	if len(skipped) > 1 {
		out += fmt.Sprintf(" (%d more image(s))", len(skipped)-1)
	}
	return out
}
