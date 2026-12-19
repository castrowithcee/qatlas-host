package service

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// normalizeHandover checks a proposal of a kind of control.HandoverProposalKinds, which only a handover of a control
// station submits. It has no command, path or secret; whether the state of the handover allows it was decided before.
func (p *proposalHooks) normalizeHandover(ctx context.Context, kind string, content json.RawMessage) (any, *control.Error) {
	if proposals.SubmitterOf(ctx).Station == "" {
		return nil, invalid("a proposal of the kind %s comes from a control station that leads a handover, not from a user of the host", kind)
	}
	c, ok := handoverContent(kind, content)
	if !ok || !control.ValidHandoverID(c.id) || !control.ValidStationStackName(c.stack) || !control.ValidHandoverName(c.peer) {
		return nil, invalid("the content of the %s proposal is not valid", kind)
	}
	if kind != control.ProposalKindStackHandoverImport && (p.stackKnown == nil || !p.stackKnown(c.stack)) {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	return c.content, nil
}

// handoverParts are a decoded content with what every kind of it has.
type handoverParts struct {
	content         any
	id, stack, peer string
}

// handoverContent decodes the content of a proposal of kind and checks what only that kind has.
func handoverContent(kind string, raw json.RawMessage) (handoverParts, bool) {
	switch kind {
	case control.ProposalKindStackHandoverExport:
		var c control.ProposalHandoverExport
		ok := proposals.DecodeStrict(raw, &c) == nil && stackarchive.ValidRecipient(c.Recipient)
		return handoverParts{c, c.ID, c.Stack, c.TargetName}, ok
	case control.ProposalKindStackHandoverImport:
		var c control.ProposalHandoverImport
		ok := proposals.DecodeStrict(raw, &c) == nil && control.ValidHandoverRecipient(c.Recipient) && control.ValidHandoverSum(c.SHA256) &&
			c.Size > 0 && c.Size <= control.HandoverMaxBytes
		return handoverParts{c, c.ID, c.Stack, c.SourceName}, ok
	}
	var c control.ProposalHandoverRemove
	ok := proposals.DecodeStrict(raw, &c) == nil
	return handoverParts{c, c.ID, c.Stack, c.TargetName}, ok
}
