package service

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// route returns the engine responsible for a stack: that of the source owning its name, else the first that
// remembers it, else the first source, which refuses it as unknown.
func (s *sourceSet) route(name string) (*engine.Engine, error) {
	srcs := s.sources()
	switch len(srcs) {
	case 0:
		return nil, engine.ErrNoRepo
	case 1:
		return srcs[0].eng, nil // whoever owns the name, it is this one: no need to read every stack
	}
	if m := s.owners.Load(); m != nil {
		if src := (*m)[name]; src != nil && slices.Contains(srcs, src) {
			return src.eng, nil
		}
	} else if src := s.resolve().owner[name]; src != nil {
		return src.eng, nil
	}
	for _, src := range srcs {
		if _, ok, err := src.eng.Stack(name); err == nil && ok {
			return src.eng, nil
		}
	}
	return srcs[0].eng, nil
}

// Together stores the records fn makes with one write per source and one look at who owns the stacks, see
// engine.Engine.Together.
func (s *sourceSet) Together(fn func()) error {
	s.togetherMu.Lock()
	defer s.togetherMu.Unlock()
	srcs := s.sources()
	if len(srcs) > 1 {
		owner := s.resolve().owner
		s.owners.Store(&owner)
		defer s.owners.Store(nil)
	}
	var errs []error
	for _, src := range srcs {
		inner := fn
		fn = func() { errs = append(errs, src.eng.Together(inner)) }
	}
	fn()
	return errors.Join(errs...)
}

func (s *sourceSet) CheckUpdate(ctx context.Context, name string) (stacks.Stack, error) {
	return routed(s, name, func(e *engine.Engine) (stacks.Stack, error) { return e.CheckUpdate(ctx, name) })
}

// CheckUpdates is CheckUpdate for many stacks with one reading of each source; the answers have the order of names.
func (s *sourceSet) CheckUpdates(ctx context.Context, names []string) []engine.UpdateBase {
	out := make([]engine.UpdateBase, len(names))
	if len(names) == 1 {
		out[0].Stack, out[0].Err = s.CheckUpdate(ctx, names[0])
		return out
	}
	of := map[*engine.Engine][]int{}
	var owner map[string]*source
	if len(s.sources()) > 1 {
		owner = s.resolve().owner
	}
	for i, name := range names {
		var e *engine.Engine
		if src := owner[name]; src != nil {
			e = src.eng
		} else if e, out[i].Err = s.route(name); out[i].Err != nil {
			continue
		}
		of[e] = append(of[e], i)
	}
	for e, at := range of {
		part := make([]string, len(at))
		for j, i := range at {
			part[j] = names[i]
		}
		for j, r := range e.CheckUpdates(ctx, part) {
			out[at[j]] = r
		}
	}
	return out
}
