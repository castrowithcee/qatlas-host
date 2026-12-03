package service

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	textNoPort   = "no service of the stack names a port that qhost can reach"
	textNoPortRL = "no service of the stack publishes a port, and the container engine is rootless, so only published ports are reachable"
)

// checkSuggestService proposes HTTP checks and, on request, asks the container of the own stack once.
type checkSuggestService struct {
	eng      *sourceSet
	docker   compose.ContainerReader
	rootless bool
}

func registerCheckSuggest(r *control.Registry, eng *sourceSet, d compose.ContainerReader, engineID string) error {
	s := &checkSuggestService{eng: eng, docker: d, rootless: rootlessEngine(engineID)}
	return r.Register(control.CheckSuggestCommand, inStack(reading(s.handle), stackField))
}

func (s *checkSuggestService) handle(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.CheckSuggestArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if a.Stack == "" {
		return nil, control.NewError(control.CodeBadRequest, "a stack name is required")
	}
	st, err := s.ownStack(a.Stack)
	if err != nil {
		return nil, err
	}
	res := control.CheckSuggestResult{Stack: printable(st.Name), Suggestions: []control.CheckSuggestion{}}
	if st.Rules != nil && st.Rules.Check.HTTP != nil {
		res.Existing = true
		return res, nil
	}
	sctx, cancel := context.WithTimeout(ctx, control.CheckSuggestTimeout)
	defer cancel()
	// Ports of the running container are read only for services whose compose files name none; a stack that is
	// not running or an engine that cannot answer just gives fewer suggestions.
	runtime, _ := compose.RuntimePorts(sctx, s.docker, st.Name, stacks.RuntimeServices(st, s.rootless))
	found := stacks.SuggestHTTPChecks(st, s.rootless, runtime)
	if found, err = narrowSuggestions(found, a); err != nil {
		return nil, err
	}
	for _, f := range found {
		res.Suggestions = append(res.Suggestions, control.CheckSuggestion{
			Service: printable(f.Service), Image: printable(f.Image), Port: f.Port, PortSource: f.PortSource, Path: f.Path,
			Status: f.Status, Contains: f.Contains, Excludes: f.Excludes, Weak: f.Weak,
		})
	}
	res.Choose = len(found) > 1
	switch {
	case len(found) == 0 && s.rootless:
		res.Reason = textNoPortRL
	case len(found) == 0:
		res.Reason = textNoPort
	case a.Probe:
		s.probe(sctx, st.Name, found, res.Suggestions)
	}
	return res, nil
}

// narrowSuggestions keeps the suggestions for the service and, when given, the port the arguments name.
func narrowSuggestions(found []stacks.HTTPSuggestion, a control.CheckSuggestArgs) ([]stacks.HTTPSuggestion, error) {
	if a.Service == "" {
		return found, nil
	}
	var kept []stacks.HTTPSuggestion
	for _, f := range found {
		if f.Service == a.Service && (a.Port == 0 || f.Port == a.Port) {
			kept = append(kept, f)
		}
	}
	if len(kept) == 0 {
		return nil, control.NewError(control.CodeInvalid, "the stack has no such service with a port to suggest")
	}
	return kept, nil
}

// ownStack finds the stack among those this service owns, readable.
func (s *checkSuggestService) ownStack(name string) (stacks.Stack, error) {
	owned, _, err := s.eng.ownedStacks()
	if err != nil {
		return stacks.Stack{}, err
	}
	for _, ref := range owned {
		switch {
		case ref.st.Name != name:
		case ref.st.Err != nil:
			return stacks.Stack{}, runsAnswer(engine.ErrUnreadable)
		default:
			return ref.st, nil
		}
	}
	return stacks.Stack{}, runsAnswer(engine.ErrUnknownStack)
}

// probe asks the container of each suggestion once, all at once. The address comes from the engine for the
// service and port of the suggestion, which come from the stack's files and the program's list, never from the
// request.
func (s *checkSuggestService) probe(ctx context.Context, project string, found []stacks.HTTPSuggestion, out []control.CheckSuggestion) {
	k := &compose.Checker{Containers: s.docker, Rootless: s.rootless}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, f := range found {
		wg.Go(func() {
			h := stacks.HTTPCheck{Service: f.Service, Port: f.Port, Path: f.Path, Scheme: stacks.SchemeHTTP, Status: f.Status,
				Contains: f.Contains, Excludes: f.Excludes}
			ans := k.Try(ctx, project, h)
			p := &control.CheckProbe{Status: ans.Status, ContainsFound: ans.ContainsFound, ExcludesFound: ans.ExcludesFound, Failure: printable(ans.Failure)}
			p.Matches = ans.Failure == "" && ans.Status == f.Status && (ans.ContainsFound == nil || *ans.ContainsFound) && (ans.ExcludesFound == nil || !*ans.ExcludesFound)
			mu.Lock()
			out[i].Probe = p
			mu.Unlock()
		})
	}
	wg.Wait()
}
