package tui

import (
	"context"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeLimits is what the fake keeps of the limits and of the stacks held back, by engine; "" is the system engine.
// errs "limits:<engine>", "held:<engine>", "admit:<engine>" and "limitsset:<engine>" fail those calls.
type fakeLimits struct {
	limitsBy  map[string]control.StackLimitsResult
	heldBy    map[string][]control.HeldSource
	admits    []control.AdmitStacksArgs
	limitSets []control.StackLimitsSetArgs
}

func limitsEngine(ctx context.Context) string {
	if e := EngineOf(ctx); e != control.EngineSystem {
		return e
	}
	return ""
}

var demoLimits = control.StackLimitsResult{StackLimits: control.StackLimits{MaxStacks: 256, MaxNew: 10},
	Defaults: control.StackLimits{MaxStacks: 256, MaxNew: 10}, Highest: 2000, Known: 20}

func (f *fakeBackend) StackLimits(ctx context.Context, args control.StackLimitsShowArgs) (control.StackLimitsResult, error) {
	f.count("limits")
	if err := f.fail("limits", limitsEngine(ctx)); err != nil {
		return control.StackLimitsResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	res, ok := f.limitsBy[limitsEngine(ctx)]
	if !ok {
		res = demoLimits
	}
	return triedLimits(res, args), nil
}

// triedLimits answers as the service does for one source that holds res.Held stacks back.
func triedLimits(res control.StackLimitsResult, args control.StackLimitsShowArgs) control.StackLimitsResult {
	if args.MaxStacks != nil {
		res.MaxStacks = *args.MaxStacks
	}
	if args.MaxNew != nil {
		res.MaxNew = *args.MaxNew
	}
	res.Starts, res.Left = 0, res.Held
	if res.Held <= res.MaxNew && res.Known+res.Held <= res.MaxStacks {
		res.Starts, res.Left = res.Held, 0
	}
	if n := res.Known + args.Adding; args.Adding > 0 && n > res.MaxStacks {
		res.Over = append(res.Over, control.StackLimitOver{Limit: control.StackLimitStacks, Max: res.MaxStacks, Count: n})
	}
	if args.Adding > res.MaxNew {
		res.Over = append(res.Over, control.StackLimitOver{Limit: control.StackLimitNew, Max: res.MaxNew, Count: args.Adding})
	}
	return res
}

func (f *fakeBackend) StackLimitsSet(ctx context.Context, args control.StackLimitsSetArgs) (control.StackLimitsResult, error) {
	if err := f.act("limitsset", limitsEngine(ctx)); err != nil {
		return control.StackLimitsResult{}, err
	}
	res, err := f.StackLimits(ctx, control.StackLimitsShowArgs{MaxStacks: args.MaxStacks, MaxNew: args.MaxNew})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limitSets = append(f.limitSets, args)
	if f.limitsBy == nil {
		f.limitsBy = map[string]control.StackLimitsResult{}
	}
	f.limitsBy[limitsEngine(ctx)] = res
	return res, err
}

func (f *fakeBackend) HeldStacks(ctx context.Context) (control.HeldStacksResult, error) {
	f.count("held")
	if err := f.fail("held", limitsEngine(ctx)); err != nil {
		return control.HeldStacksResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return control.HeldStacksResult{Sources: f.heldBy[limitsEngine(ctx)]}, nil
}

func (f *fakeBackend) AdmitStacks(ctx context.Context, args control.AdmitStacksArgs) (control.AdmitStacksResult, error) {
	f.mu.Lock()
	f.admits = append(f.admits, args)
	f.mu.Unlock()
	if err := f.act("admit", limitsEngine(ctx)); err != nil {
		return control.AdmitStacksResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	res := control.AdmitStacksResult{Source: args.Source, Admitted: len(args.Stacks), Starts: len(args.Stacks)}
	for _, src := range f.heldBy[limitsEngine(ctx)] {
		if src.Source == args.Source && args.Digest != "" {
			res.Admitted, res.Starts = src.Count, src.Starts
		}
	}
	return res, nil
}

// holdBack makes the fake hold count new stacks of the folder at path back in the service of engine, with the first
// three that cannot start for a reason each, and tells of them in the status.
func (f *fakeBackend) holdBack(engine, path string, count int, limits ...string) *fakeBackend {
	src := control.HeldSource{Path: path, Digest: "digest-of-the-list", Starts: count,
		HeldInfo: control.HeldInfo{ID: "incident-1", Since: at(30, 14, 0), Count: count, Limits: limits}}
	blocked := []string{"unreadable", "local-changes", "name-collision"}
	for i := range count {
		s := control.HeldStack{Name: fmt.Sprintf("new-%03d", i+1), Folder: fmt.Sprintf("apps/new-%03d", i+1)}
		if count > len(blocked) && i < len(blocked) {
			s.Blocked = blocked[i]
			src.Starts--
		}
		src.Stacks = append(src.Stacks, s)
	}
	sources := f.status.Engine.Sources
	for i := range sources {
		if sources[i].Path == path && inEngine(sources[i].Engine, engine) {
			info := src.HeldInfo
			sources[i].Held, src.Source = &info, sources[i].ID
		}
	}
	if engine == control.EngineSystem {
		engine = ""
	}
	f.status.Engine.Limits = &control.StackLimits{MaxStacks: 256, MaxNew: 10}
	res := demoLimits
	res.Held, res.Left = count, count
	if f.heldBy == nil {
		f.heldBy, f.limitsBy = map[string][]control.HeldSource{}, map[string]control.StackLimitsResult{}
	}
	f.heldBy[engine], f.limitsBy[engine] = append(f.heldBy[engine], src), res
	return f
}
