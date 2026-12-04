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
	// Patch is the higher patch of the same release line a fixed-tag image has on the registry, "" for none.
	// It is only a hint: qhost never takes it.
	Patch string
	// Newer is set when the registry has a newer image under the floating or incomplete tag than the one the
	// service runs. It is only a hint: qhost never pulls it.
	Newer bool
}

// PatchHint is a patch the last update check found for the fixed tag Current of a service's image, or, with
// Newer set, a newer image under the floating or incomplete tag Current.
type PatchHint struct {
	Service, Image, Current, Available string
	Newer                              bool
}

// Patches gives Check the patches found by the update checks, by stack name. A hint whose Current is no longer
// the tag in the compose file is ignored.
func Patches(by map[string][]PatchHint) Option { return func(o *options) { o.patches = by } }

// withPatch adds the hint for the image with the fixed tag, if the checks found one.
func (p *problem) withPatch(hints []PatchHint, tag string) {
	for _, h := range hints {
		if h.Service == p.img.Service && h.Image == p.img.Image && h.Current == tag && tag != "" {
			if h.Newer {
				p.img.Newer = true
				p.img.Reason += "; newer image under the same tag"
				return
			}
			p.img.Patch = h.Available
			p.img.Reason += "; patch available: " + h.Available
			return
		}
	}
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

// Patches is how many images of the stack have a patch or a newer image under their tag available that an
// update leaves alone.
func (r Report) Patches() int {
	n := 0
	for _, f := range r.Functions {
		for _, u := range f.NotUpdated {
			if f.Name == FuncUpdate && (u.Patch != "" || u.Newer) {
				n++
			}
		}
	}
	return n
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
