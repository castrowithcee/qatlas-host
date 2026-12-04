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
func findingProblems(s stacks.Stack, patches []PatchHint) (skipped []problem, floating map[string]bool) {
	floating = map[string]bool{}
	for _, fd := range s.Findings {
		switch fd.Kind {
		case stacks.FindingFixedTag, stacks.FindingDefaultImage:
			p := newProblem(fd.Service, fd.Image, fd.Kind, fd.Detail, fixVersionVariable)
			if fd.Kind == stacks.FindingFixedTag {
				p.withPatch(patches, fd.Tag)
			}
			skipped = append(skipped, p)
		case stacks.FindingFloatingTag:
			floating[fd.Service] = true
			p := newProblem(fd.Service, fd.Image, fd.Kind, fd.Detail+", so there is no version to compare",
				"Set the version in .env to a release with a MAJOR.MINOR.PATCH core such as 1.2.3; do not use latest or other floating tags.")
			p.withPatch(patches, fd.Tag)
			skipped = append(skipped, p)
		}
	}
	return skipped, floating
}

// incompleteProblem says why the value of an image's version variable is not compared: it is a pre-release, or it
// has no MAJOR.MINOR.PATCH core at all.
func incompleteProblem(img stacks.ImageVar) problem {
	kind, what, fix := SkipNoCore, "which has no MAJOR.MINOR.PATCH core", "a release with a MAJOR.MINOR.PATCH core such as 1.2.3."
	if p, ok := version.Split(img.Value); ok && p.Prerelease {
		kind, what, fix = SkipPrerelease, "which is a pre-release that qhost does not compare", "a stable release such as 1.2.3."
	}
	return newProblem(img.Service, img.Image, kind, fmt.Sprintf("variable %s holds %q, %s", img.Var, img.Value, what),
		"Set "+img.Var+" in .env to "+fix)
}

// notUpdated names the first image the update leaves alone, in every update mode.
func notUpdated(skipped []problem) string {
	if len(skipped) == 0 {
		return ""
	}
	out := "; not updated: " + skipped[0].cause()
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

// secretsEnvProblem: the version variable of the image is set in secrets.env, which qhost does not update.
func secretsEnvProblem(img stacks.ImageVar) problem {
	return newProblem(img.Service, img.Image, SkipSecretsEnv,
		fmt.Sprintf("variable %s is set in secrets.env, not in .env", img.Var), "Move "+img.Var+" from secrets.env to .env.")
}

// defaultVersionProblem: the version of the image comes only from a default in the compose file, which stops the
// update of the whole stack.
func defaultVersionProblem(img stacks.ImageVar) problem {
	if img.Whole {
		return newProblem(img.Service, img.Image, stacks.FindingDefaultImage,
			fmt.Sprintf("the image %s comes from a default in the compose file, not from .env", img.Var),
			"Set "+img.Var+" in .env to the whole image, such as "+img.Image+":"+img.Value+".")
	}
	return newProblem(img.Service, img.Image, stacks.FindingDefaultImage,
		fmt.Sprintf("the version of %s comes from a default in the compose file, not from .env", img.Var),
		"Set "+img.Var+" in .env and drop the default from the image reference.")
}
