package updates

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/version"
)

// newer finds, for each image of the stack with a floating tag or a tag without a complete MAJOR.MINOR.PATCH
// version, whether the registry now has another image under that tag than the one the service runs. It compares
// the manifest digest of the tag, read with one HEAD request per tag and run, with the repository digest of the
// service's fingerprint. A service without a fingerprint, an unreadable digest or the same digest gets no note:
// a failure is not reported.
func (r *run) newer(ctx context.Context, st stacks.Stack) []engine.PatchNote {
	out := []engine.PatchNote{}
	if r.d.Running == nil {
		return out
	}
	running := r.d.Running(st.Name)
	for _, f := range st.Findings {
		if len(out) == engine.MaxUpdateItems || !floatingOrIncomplete(f) {
			continue
		}
		fp, ok := fingerprintOf(running, f)
		if !ok {
			continue
		}
		if d := r.digest(ctx, f.Image, f.Tag); d != "" && d != fp.RepoDigest {
			out = append(out, engine.PatchNote{Service: clip(f.Service), Image: clip(f.Image), Current: clip(f.Tag), Available: d, Newer: true})
		}
	}
	return out
}

func floatingOrIncomplete(f stacks.Finding) bool {
	if f.Tag == "" {
		return false
	}
	if f.Kind == stacks.FindingFloatingTag {
		return true
	}
	_, complete := version.Split(f.Tag)
	return f.Kind == stacks.FindingFixedTag && !complete
}

// fingerprintOf is the fingerprint of the service that runs the image of f with its tag, if it has a repository
// digest. A service whose image differs, such as after the compose file changed, has none to compare.
func fingerprintOf(running []engine.ImageFingerprint, f stacks.Finding) (engine.ImageFingerprint, bool) {
	for _, fp := range running {
		if fp.Service == f.Service && fp.Image == f.Image+":"+f.Tag && fp.RepoDigest != "" {
			return fp, true
		}
	}
	return engine.ImageFingerprint{}, false
}

// digest returns the digest of the tag, asking the registry only the first time in a run. "" means unknown.
func (r *run) digest(ctx context.Context, image, tag string) string {
	key := image + ":" + tag
	if d, ok := r.digests[key]; ok {
		return d
	}
	var d string
	if repo, err := registry.ParseRepo(image); err == nil {
		if c, _ := r.client(repo.Host); c != nil {
			var derr error
			if d, derr = c.Digest(ctx, repo, tag); derr != nil {
				d = ""
				r.retryAfter = max(r.retryAfter, registry.RetryAfter(derr))
			}
		}
	}
	r.digests[key] = d
	return d
}
