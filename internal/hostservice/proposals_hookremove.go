package hostservice

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeHookRemove checks a proposal of kind hook-remove: the ID must name a webhook the receiver has now. The
// stored content carries the stack and instance of that webhook, so the approval can tell a replaced one. It removes
// nothing.
func normalizeHookRemove(content json.RawMessage, hooks func() ([]control.ProposalHookRemove, error)) (any, *control.Error) {
	var c control.ProposalHookRemoveRequest
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, proposals.Invalid("the content of a %s proposal must be a JSON object with the field id only", control.ProposalKindHookRemove)
	}
	if !control.ValidHookID(c.ID) {
		return nil, proposals.Invalid("the webhook ID is not valid")
	}
	if hooks == nil {
		return nil, proposals.Invalid("the webhook receiver is not set up, so there is no webhook")
	}
	list, err := hooks()
	if err != nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	for _, h := range list {
		if h.ID == c.ID {
			return h, nil
		}
	}
	return nil, control.NewError(control.CodeNoSuchHook, "no webhook has this ID")
}
