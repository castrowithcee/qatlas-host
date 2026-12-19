package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeStackAction checks a proposal of kind stack-action: the action must be a known one and the stack must
// be known to the service. It changes nothing and holds no command; the stack name is only compared with the
// known stacks. The action update is one of control stations only, and only for a stack whose stored update check
// offers an update within its rule.
func (p *proposalHooks) normalizeStackAction(ctx context.Context, content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackAction
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, action and reason only",
			control.ProposalKindStackAction)
	}
	if station := proposals.SubmitterOf(ctx).Station != ""; !slices.Contains(control.StackActions, c.Action) && !(station && c.Action == control.StackActionUpdate) {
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
	if c.Action == control.StackActionUpdate && !p.updateOffered(c.Stack) {
		return nil, invalid("the stored update check of the stack offers no update within its rule")
	}
	return c, nil
}

// updateOffered reports whether the stored update check of the stack offers a newer version within its rule.
func (p *proposalHooks) updateOffered(stack string) bool {
	if p.updateBase == nil {
		return false
	}
	check, _, err := p.updateBase(stack)
	return err == nil && check != nil && slices.ContainsFunc(check.Items, func(it engine.UpdateItem) bool {
		return it.Status == engine.UpdateAvailable && it.Selected != "" && it.Selected != it.Current
	})
}
