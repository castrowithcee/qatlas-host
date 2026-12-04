package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

var rollbackRunShape = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{8}$`)

// rollbackCheck is the check of return.check with the data kept, the one that does not depend on the data
// choice, answered as the command answers it.
func (s *sourceSet) rollbackCheck(ctx context.Context, stack, run string) (control.ReturnCheckResult, error) {
	plan, err := s.CheckReturn(ctx, stack, run, engine.DataKeep)
	if err != nil {
		return control.ReturnCheckResult{}, returnAnswer(err)
	}
	return returnCheckResult(control.ReturnArgs{Stack: stack}, plan), nil
}

// normalizeRollback checks a proposal of kind rollback with the check of return.check and binds it to the way
// back as it is now: the run and the head of the working copy. The schema has no member for the data choice, so
// a field that names one is an unknown field and refuses the proposal; nothing is dropped. It changes nothing
// and reaches no network.
func (p *proposalHooks) normalizeRollback(ctx context.Context, content json.RawMessage) (any, *control.Error) {
	var c control.ProposalRollbackInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack and run only; "+
			"the person who approves chooses what happens to the data", control.ProposalKindRollback)
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	if !rollbackRunShape.MatchString(c.Run) {
		return nil, invalid("the run id is not valid")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the stack is not known to the service")
	}
	if p.rollbackCheck == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	res, err := p.rollbackCheck(ctx, c.Stack, c.Run)
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return nil, ce
		}
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	res.Stack, res.Run = c.Stack, c.Run
	return control.ProposalRollback{Stack: c.Stack, Run: c.Run, Base: control.RollbackBase(res)}, nil
}
