package service

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeNotifyRemove checks a proposal of kind notify-remove: the channel must exist now. It removes nothing.
func (p *proposalHooks) normalizeNotifyRemove(content json.RawMessage) (any, *control.Error) {
	known := p.channelKnown
	if known == nil {
		known = func(string) (bool, error) { return false, nil }
	}
	return proposals.NormalizeNotifyRemove(control.ProposalKindNotifyRemove, content, notifier.ValidName, known)
}

// normalizeGrantRemove checks a proposal of kind grant-remove: the ID must name a grant that is stored now. The
// stored content carries the user, action and stack of that grant, so the approval can tell a replaced grant. The
// grant of a control station is refused. It removes nothing.
func (p *proposalHooks) normalizeGrantRemove(content json.RawMessage) (any, *control.Error) {
	if p.grants == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	var c control.ProposalGrantRemoveRequest
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the field id only", control.ProposalKindGrantRemove)
	}
	if !control.ValidGrantID(c.ID) {
		return nil, invalid("the grant ID is not valid")
	}
	list, err := p.grants.load()
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return nil, ce
		}
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	for _, g := range list {
		if g.ID == c.ID {
			if g.Station != "" {
				return nil, invalid("the grant of a control station is no matter of a proposal; root removes it with 'qhost grant remove'")
			}
			return control.ProposalGrantRemove{ID: g.ID, User: g.User, Action: g.Action, Stack: g.Stack}, nil
		}
	}
	return nil, control.NewError(control.CodeNoSuchGrant, "no grant has this ID")
}

// normalizeCredentialDelete checks a proposal of kind credential-delete: the credential must be stored now. It reads
// the names only, never a value.
func (p *proposalHooks) normalizeCredentialDelete(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalCredentialDelete
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the field name only", control.ProposalKindCredentialDelete)
	}
	if !credentials.ValidName(c.Name) {
		return nil, invalid("the credential name is not valid")
	}
	if p.credentialKnown == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	exists, err := p.credentialKnown(c.Name)
	if err != nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	if !exists {
		return nil, control.NewError(control.CodeNoSuchCredential, "there is no credential of this name")
	}
	return c, nil
}

// credentialKnown returns the check of a credential name against the names the store lists.
func credentialKnown(st *credentials.Store) func(string) (bool, error) {
	return func(name string) (bool, error) {
		entries, err := st.List()
		if err != nil {
			return false, err
		}
		for _, e := range entries {
			if e.Name == name {
				return true, nil
			}
		}
		return false, nil
	}
}
