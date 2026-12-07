package service

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeStackAction checks a proposal of kind stack-action: the action must be a known one and the stack must
// be known to the service. It changes nothing and holds no command; the stack name is only compared with the
// known stacks.
func (p *proposalHooks) normalizeStackAction(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackAction
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, action and reason only",
			control.ProposalKindStackAction)
	}
	if !slices.Contains(control.StackActions, c.Action) {
		return nil, invalid("the action must be one of %s", strings.Join(control.StackActions, ", "))
	}
	if utf8.RuneCountInString(c.Reason) > control.ProposalMaxReasonChars || strings.IndexFunc(c.Reason, unicode.IsControl) >= 0 {
		return nil, invalid("the reason is printable text of at most %d characters", control.ProposalMaxReasonChars)
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	return c, nil
}
