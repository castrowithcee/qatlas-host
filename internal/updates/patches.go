package updates

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/version"
)

// patches finds, for each image of the stack with a fixed, complete tag, the highest patch of the same release
// line (major and minor) and variant on its registry. The result is never nil, so it replaces the earlier one. An
// image whose tag list cannot be read or has no higher patch gets no note: a failure is not reported.
func (r *run) patches(ctx context.Context, st stacks.Stack) []engine.PatchNote {
	out := []engine.PatchNote{}
	for _, f := range st.Findings {
		if f.Kind != stacks.FindingFixedTag || f.Tag == "" || len(out) == engine.MaxUpdateItems {
			continue
		}
		repo, err := registry.ParseRepo(f.Image)
		if err != nil {
			continue
		}
		res := r.list(ctx, repo)
		if res.text != "" {
			continue
		}
		sel, err := version.Select(version.Input{Current: f.Tag, Candidates: res.tags, Ceiling: version.CeilingPatch})
		if err != nil || sel.Status != version.StatusUpdate {
			continue
		}
		out = append(out, engine.PatchNote{Service: clip(f.Service), Image: clip(f.Image), Current: clip(f.Tag), Available: clip(sel.Selected)})
	}
	return out
}
