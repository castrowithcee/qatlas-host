package service

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (s *repoService) handleStacks(_ context.Context, raw json.RawMessage) (any, error) {
	var none struct{}
	if err := decodeArgs(raw, &none); err != nil {
		return nil, err
	}
	_, r, err := s.set.ownedStacks()
	if err != nil {
		return nil, err
	}
	res := control.StacksResult{Dir: s.firstDir(), Stacks: make([]control.StackInfo, 0, len(r.all))}
	// Everything below comes from the working copy and may reach a terminal: it is reduced to printable text.
	for _, ref := range sortedRefs(r.all) {
		st := ref.st
		info := control.StackInfo{Name: printable(st.Name), Folder: printable(st.Folder), Update: st.UpdateMode(), Images: []control.ImageInfo{},
			Findings: len(st.Findings), Source: ref.src.conf.ID, SourceDir: ref.src.conf.Path}
		trigger, interval := st.UpdateTrigger()
		info.Trigger, info.Interval = trigger, int(interval/time.Second)
		if st.Rules != nil {
			info.PromoteSource = st.Rules.Update.PromoteSource
		}
		for _, img := range st.Images {
			info.Images = append(info.Images, control.ImageInfo{
				Service: printable(img.Service), Image: printable(img.Image), Var: printable(img.Var), Version: printable(img.Value),
			})
		}
		for _, v := range st.Volumes {
			info.Volumes = append(info.Volumes, printable(v))
		}
		detail, blocked := r.blocked[ref.src][st.Name]
		if blocked {
			info.Collision = printable(detail)
		}
		switch {
		case st.Err != nil:
			info.Error = printable(st.Err.Error())
		case !blocked && s.stopped != nil:
			info.Stopped = s.stopped(st.Name)
		}
		res.Stacks = append(res.Stacks, info)
	}
	return res, nil
}

// sortedRefs orders stacks by name and, for one name, by source.
func sortedRefs(refs []stackRef) []stackRef {
	out := slices.Clone(refs)
	slices.SortStableFunc(out, func(a, b stackRef) int { return cmp.Compare(a.st.Name, b.st.Name) })
	return out
}
