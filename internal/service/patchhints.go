package service

import "github.com/castrowithcee/qatlas-host/internal/stackcheck"

// patchHints are the patches the last update checks found, by stack name. Without a readable state there are none.
func (r *repoService) patchHints() map[string][]stackcheck.PatchHint {
	if r.set == nil {
		return nil
	}
	snap, err := r.set.Snapshot()
	if err != nil {
		return nil
	}
	out := map[string][]stackcheck.PatchHint{}
	for name, st := range snap.State.Stacks {
		if st.Updates == nil {
			continue
		}
		for _, p := range st.Updates.Patches {
			out[name] = append(out[name], stackcheck.PatchHint{Service: p.Service, Image: p.Image, Current: p.Current, Available: p.Available, Newer: p.Newer})
		}
	}
	return out
}
