package service

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func (s *repoService) handleStacks(ctx context.Context, raw json.RawMessage) (any, error) {
	var none struct{}
	if err := decodeArgs(raw, &none); err != nil {
		return nil, err
	}
	_, r, err := s.set.ownedStacks()
	if err != nil {
		return nil, err
	}
	// A finding is an error or a warning of the stack check, as the TUI counts them.
	reports, err := s.checkReports(ctx, "")
	if err != nil {
		return nil, err
	}
	found, notUpdated, patches := map[[2]string]int{}, map[[2]string]int{}, map[[2]string]int{}
	for _, rep := range reports {
		found[[2]string{rep.source, rep.Stack}] = rep.Problems()
		notUpdated[[2]string{rep.source, rep.Stack}] = rep.NotUpdated()
		patches[[2]string{rep.source, rep.Stack}] = rep.Patches()
	}
	ports, _ := hostfirewall.ReadPortsList(s.portsFile) // an unreadable list shows no hint
	res := control.StacksResult{Dir: s.firstDir(), Stacks: make([]control.StackInfo, 0, len(r.all))}
	// Everything below comes from the working copy and may reach a terminal: it is reduced to printable text.
	for _, ref := range sortedRefs(r.all) {
		st := ref.st
		info := control.StackInfo{Name: printable(st.Name), Folder: printable(st.Folder), Update: st.UpdateMode(), Images: []control.ImageInfo{},
			Findings: found[[2]string{ref.src.conf.ID, st.Name}], NotUpdated: notUpdated[[2]string{ref.src.conf.ID, st.Name}], Patches: patches[[2]string{ref.src.conf.ID, st.Name}], Source: ref.src.conf.ID, SourceDir: ref.src.conf.Path}
		trigger, interval := st.UpdateTrigger()
		info.Trigger, info.Interval = trigger, int(interval/time.Second)
		if st.Rules != nil {
			info.PromoteSource = st.Rules.Update.PromoteSource
			info.Ceiling = st.Rules.Update.Ceiling
			info.Major = st.Rules.Update.Major
		}
		for _, img := range st.Images {
			info.Images = append(info.Images, control.ImageInfo{
				Service: printable(img.Service), Image: printable(img.Image), Var: printable(img.Var), Version: printable(img.Value),
			})
		}
		for _, v := range st.Volumes {
			info.Volumes = append(info.Volumes, printable(v))
		}
		info.BlockedPorts = blockedPorts(ports, st)
		published, complete := publishedPorts(st)
		info.PublishedPorts, info.PortsUnknown = published, !complete
		detail, blocked := r.blocked[ref.src][st.Name]
		if blocked {
			info.Collision = printable(detail)
		}
		switch {
		case st.Err != nil:
			info.Error = printable(st.Err.Error())
		case !blocked:
			info.Stopped, info.StoppedOutside = ref.src.stopMarks(st.Name)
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

type sourcedReport struct {
	stackcheck.Report
	source string
}

// checkReports runs the stack check on the stack called name, or on every stack when name is empty, and
// returns the reports ordered by stack name.
func (s *repoService) checkReports(ctx context.Context, name string) ([]sourcedReport, error) {
	_, r, err := s.set.ownedStacks()
	if err != nil {
		return nil, err
	}
	bySource := map[*source][]stacks.Stack{}
	var order []*source
	refs := r.all
	if name != "" {
		// A stack held back can be checked before it is let in.
		refs = slices.Concat(r.all, r.held)
	}
	for _, ref := range refs {
		if name != "" && ref.st.Name != name {
			continue
		}
		if _, ok := bySource[ref.src]; !ok {
			order = append(order, ref.src)
		}
		bySource[ref.src] = append(bySource[ref.src], ref.st)
	}
	if name != "" && len(order) == 0 {
		return nil, control.NewError(control.CodeNoSuchStack, "no such stack in the working copy")
	}
	var reports []sourcedReport
	for _, src := range order {
		cfg := s.set.gitConfig(src.conf)
		wc, err := s.set.git.Open(cfg, src.conf.Path)
		if err != nil {
			return nil, gitFailure(err)
		}
		git, err := checkGitOf(ctx, wc, bySource[src])
		if err != nil {
			return nil, gitFailure(err)
		}
		// Only the local mode has no remote a versioned secret could reach.
		reps, err := stackcheck.Check(ctx, bySource[src], git, !cfg.Local, s.checkOptions(ctx, bySource[src])...)
		if err != nil {
			return nil, gitFailure(err)
		}
		for _, r := range reps {
			reports = append(reports, sourcedReport{r, src.conf.ID})
		}
	}
	slices.SortStableFunc(reports, func(a, b sourcedReport) int { return cmp.Compare(a.Stack, b.Stack) })
	return reports, nil
}
