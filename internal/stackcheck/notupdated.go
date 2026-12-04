package stackcheck

import "fmt"

// The kinds of NotUpdatedImage.Kind beyond the finding kinds of the stacks package (fixed-tag, floating-tag,
// default-image), which are used as they are.
const (
	// SkipPrerelease: the version variable holds a pre-release.
	SkipPrerelease = "pre-release"
	// SkipNoCore: the version variable holds a value without a MAJOR.MINOR.PATCH core.
	SkipNoCore = "no-version-core"
	// SkipSecretsEnv: the version variable is set in secrets.env, not in .env.
	SkipSecretsEnv = "secrets-env"
)

// NotUpdatedImage is one image an update leaves alone: where it is, what kind of case it is, why, and what a
// person would change.
type NotUpdatedImage struct {
	Service string
	Image   string
	Kind    string
	Reason  string
	Fix     string
}

// problem is why an image is not updated, and what a person would change.
type problem struct{ img NotUpdatedImage }

func newProblem(service, image, kind, reason, fix string) problem {
	return problem{NotUpdatedImage{Service: service, Image: image, Kind: kind, Reason: reason, Fix: fix}}
}

// cause is the one-line text of the problem, as Function.Reason quotes it.
func (p problem) cause() string {
	return fmt.Sprintf("service %s, image %s: %s", p.img.Service, p.img.Image, p.img.Reason)
}

func (p problem) fix() string { return p.img.Fix }

func notUpdatedImages(skipped []problem) []NotUpdatedImage {
	var out []NotUpdatedImage
	for _, p := range skipped {
		out = append(out, p.img)
	}
	return out
}

// NotUpdated is how many images the update leaves alone.
func (r Report) NotUpdated() int {
	for _, f := range r.Functions {
		if f.Name == FuncUpdate {
			return len(f.NotUpdated)
		}
	}
	return 0
}
