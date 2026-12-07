package service

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// badReason is the refusal of a reason that is not printable text of the allowed length, nil for a good one.
func badReason(reason string) *control.Error {
	if utf8.RuneCountInString(reason) > control.ProposalMaxReasonChars || strings.IndexFunc(reason, unicode.IsControl) >= 0 {
		return invalid("the reason is printable text of at most %d characters", control.ProposalMaxReasonChars)
	}
	return nil
}

// normalizeStackPromote checks a proposal of kind stack-promote: target and source are two different stacks of
// this service. It reads no source and holds no version or commit; the approval reads the source, shows its
// commit and binds the run to it. The names are only compared with the known stacks.
func (p *proposalHooks) normalizeStackPromote(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackPromote
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, source and reason only",
			control.ProposalKindStackPromote)
	}
	if err := badReason(c.Reason); err != nil {
		return nil, err
	}
	if !backup.ValidStack(c.Stack) || !backup.ValidStack(c.Source) {
		return nil, invalid("the stack name and the source name are valid stack names")
	}
	if c.Stack == c.Source {
		return nil, invalid("the source and the target are the same stack")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) || !p.stackKnown(c.Source) {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack, or no such source")
	}
	return c, nil
}
