package service

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// normalizeStackBackup checks a proposal of kind stack-backup: the stack must be known to the service. It
// creates no backup; the stack name is only compared with the known stacks.
func (p *proposalHooks) normalizeStackBackup(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackBackup
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the field stack only", control.ProposalKindStackBackup)
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	return c, nil
}

// normalizeNotifyTest checks a proposal of kind notify-test: the channel must exist now. It sends nothing.
func (p *proposalHooks) normalizeNotifyTest(content json.RawMessage) (any, *control.Error) {
	known := p.channelKnown
	if known == nil {
		known = func(string) (bool, error) { return false, nil }
	}
	return proposals.NormalizeNotifyTest(control.ProposalKindNotifyTest, content, notifier.ValidName, known)
}

// normalizeWindowReset checks a proposal of kind window-reset: it has no member, and it is refused while the
// service follows the host window already, because the reset would change nothing.
func (p *proposalHooks) normalizeWindowReset(content json.RawMessage) (any, *control.Error) {
	if err := proposals.NormalizeNoMembers(control.ProposalKindWindowReset, content); err != nil {
		return nil, err
	}
	if p.ownWindow == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	own, err := p.ownWindow()
	if err != nil {
		p.log.Error("proposals: read the window", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	if !own {
		return nil, invalid("the service follows the host window already; there is no own window to remove")
	}
	return control.ProposalWindowReset{}, nil
}

// normalizeStorageClean checks a proposal of kind storage-clean: it has no member. The cleanup removes only what
// the retention of each store removes anyway, so nothing else is checked.
func (p *proposalHooks) normalizeStorageClean(content json.RawMessage) (any, *control.Error) {
	if err := proposals.NormalizeNoMembers(control.ProposalKindStorageClean, content); err != nil {
		return nil, err
	}
	return control.ProposalStorageClean{}, nil
}

// ownWindow tells whether this service has a window of its own, which a reset removes.
func (w *windowService) ownWindow() (bool, error) {
	st, err := w.sched.Status()
	return st.Origin == window.OriginOwn, err
}
