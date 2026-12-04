package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeSourceChanges checks a proposal of kind source-changes with the conditions of 'source commit' or
// 'source discard' (engine.BindChanges) and binds it to the head and the hash of each file as they are now. It
// changes nothing, reaches no network and keeps no content: the proposal names paths and hashes only. The
// secret scan stays a check of the commit itself, made when a person applies it. The schema has no member for
// the binding, so a submitter cannot set one.
func (p *proposalHooks) normalizeSourceChanges(ctx context.Context, content json.RawMessage) (any, *control.Error) {
	var c control.ProposalSourceChangesInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields source, action and files only",
			control.ProposalKindSourceChanges)
	}
	if c.Action != control.SourceChangesCommit && c.Action != control.SourceChangesDiscard {
		return nil, invalid("the action is commit or discard")
	}
	if len(c.Files) == 0 || len(c.Files) > control.MaxDiscardPaths {
		return nil, invalid("name between one and %d files", control.MaxDiscardPaths)
	}
	files := slices.Compact(slices.Sorted(slices.Values(c.Files)))
	for _, f := range files {
		if shown(f, false) != f {
			return nil, invalid("a file name has a character a terminal would act on")
		}
	}
	if p.bindChanges == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	bound, err := p.bindChanges(ctx, c.Source, c.Action == control.SourceChangesCommit, files)
	if err != nil {
		return nil, bindAnswer(err)
	}
	return control.ProposalSourceChanges{Source: c.Source, Action: c.Action, Files: files, Head: bound.Head, Hashes: bound.Hashes}, nil
}

// bindAnswer maps an error of the check to a fixed answer, the one of the command that would make the change.
func bindAnswer(err error) *control.Error {
	var ce *control.Error
	switch {
	case errors.Is(err, engine.ErrTooLarge):
		return control.NewError(control.CodeInvalid, "a file is too large to be part of a proposal")
	case errors.As(err, &ce):
		return ce
	}
	var out error = commitAnswer(err)
	if errors.As(out, &ce) {
		return ce
	}
	return control.NewError(control.CodeUnreadable, out.Error())
}

// sourceBindings returns what normalizeSourceChanges needs of the sources of the service.
func (s *sourceSet) sourceBindings() func(ctx context.Context, source string, commit bool, files []string) (engine.ChangeBinding, error) {
	return func(ctx context.Context, source string, commit bool, files []string) (engine.ChangeBinding, error) {
		e, err := s.folderEngine(source)
		if err != nil {
			return engine.ChangeBinding{}, err
		}
		return e.BindChanges(ctx, files, commit)
	}
}

// checkBinding refuses a change whose folder is not as the proposal found it, with CodeProposalChanged.
func checkBinding(ctx context.Context, e *engine.Engine, b *control.SourceBinding, files []string, commit bool) error {
	if b == nil {
		return nil
	}
	err := e.VerifyChanges(ctx, files, commit, engine.ChangeBinding{Head: b.Head, Hashes: b.Hashes})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, engine.ErrBindingChanged):
		return control.NewError(control.CodeProposalChanged, "the head or a file changed since the proposal was submitted; nothing was changed")
	}
	return bindAnswer(err)
}
