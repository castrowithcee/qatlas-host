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

// normalizeStackHold checks a proposal of kind stack-hold: the stack must be known to the service and the action
// must change something now. The state of the mark is stored as Base, so an approval can refuse once it
// changed. It changes nothing and holds no command; the stack name is only compared with the known stacks.
func (p *proposalHooks) normalizeStackHold(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackHoldInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, action and reason only",
			control.ProposalKindStackHold)
	}
	if !slices.Contains(control.HoldActions, c.Action) {
		return nil, invalid("the action must be one of %s", strings.Join(control.HoldActions, ", "))
	}
	if utf8.RuneCountInString(c.Reason) > control.ProposalMaxReasonChars || strings.IndexFunc(c.Reason, unicode.IsControl) >= 0 {
		return nil, invalid("the reason is printable text of at most %d characters", control.ProposalMaxReasonChars)
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) || p.stackStatus == nil {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	st, ok := p.stackStatus(c.Stack)
	if !ok {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	base := control.HoldBase(c.Action, st)
	if !control.HoldEffective(c.Action, base) {
		return nil, invalid("the action %s would change nothing: the stack is in that state already", c.Action)
	}
	return control.ProposalStackHold{Stack: c.Stack, Action: c.Action, Reason: c.Reason, Base: base}, nil
}

// stackStatus answers the status of one stack as the status command shows it.
func (s *sourceSet) stackStatus(name string) (control.StackStatus, bool) {
	for _, st := range engineStatus(s.snapshotsEach()).Stacks {
		if st.Name == name {
			return st, true
		}
	}
	return control.StackStatus{}, false
}
