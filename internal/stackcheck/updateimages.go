package stackcheck

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/version"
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

// incompleteProblem says why the value of an image's version variable is not compared: it is a pre-release, or it
// has no MAJOR.MINOR.PATCH core at all.
func incompleteProblem(img stacks.ImageVar) problem {
	what, fix := "which has no MAJOR.MINOR.PATCH core", "a release with a MAJOR.MINOR.PATCH core such as 1.2.3."
	if p, ok := version.Split(img.Value); ok && p.Prerelease {
		what, fix = "which is a pre-release that qhost does not compare", "a stable release such as 1.2.3."
	}
	return problem{fmt.Sprintf("service %s, image %s: variable %s holds %q, %s", img.Service, img.Image, img.Var, img.Value, what),
		"Set " + img.Var + " in .env to " + fix}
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

// sharedHint tells, for each of the updatable variables that is the tag of several images, that the update only
// chooses versions all of those images have. It is "" when no variable is shared.
func sharedHint(images []stacks.ImageVar, vars []string) string {
	var out string
	for _, v := range vars {
		var shared []string
		for _, img := range images {
			if img.Var == v && !slices.Contains(shared, img.Image) {
				shared = append(shared, img.Image)
			}
		}
		if len(shared) > 1 {
			out += "; variable " + v + " is shared by " + strings.Join(shared, ", ") + ", so only versions all images have are chosen"
		}
	}
	return out
}
