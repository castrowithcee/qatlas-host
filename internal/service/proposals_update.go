package service

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// updateBase returns the stored update check of the stack and the head of the repository that holds it, as the
// engine last recorded them. It asks no registry.
func (s *sourceSet) updateBase(name string) (*engine.UpdateCheck, string, error) {
	e, err := s.route(name)
	if err != nil {
		return nil, "", err
	}
	snap, err := e.Snapshot()
	if err != nil {
		return nil, "", err
	}
	return snap.State.Stacks[name].Updates, snap.State.Head, nil
}

// normalizeUpdateVersion checks a proposal of kind update-version against the stored result of the update check,
// which it never refreshes: the version must be one the check offers for the variable, the highest within the
// ceiling or the newer major version, so it is higher than the current one. Without a variable the stack must have
// exactly one. The proposal is bound to the current version of the variable and the head of the repository.
func (p *proposalHooks) normalizeUpdateVersion(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalUpdateVersionInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, variable and version only",
			control.ProposalKindUpdateVersion)
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	if p.stackKnown == nil || !p.stackKnown(c.Stack) || p.updateBase == nil {
		return nil, control.NewError(control.CodeInvalid, "the stack is not known to the service")
	}
	if c.Version == "" {
		return nil, invalid("name the version to move to")
	}
	check, head, err := p.updateBase(c.Stack)
	if err != nil {
		return nil, invalid("the update state of the stack cannot be read")
	}
	if check == nil || head == "" {
		return nil, invalid("the stack has no stored update check; run 'qhost stack updates --refresh' first")
	}
	item, cerr := offeredItem(check, c.Variable, c.Version)
	if cerr != nil {
		return nil, cerr
	}
	return control.ProposalUpdateVersion{Stack: c.Stack, Variable: item.Variable, Version: c.Version,
		Base: control.ProposalUpdateVersionBase{Version: item.Current, Head: head}}, nil
}

// offeredItem returns the variable the check offers version for as a newer one. Without a variable the check must
// have exactly one.
func offeredItem(check *engine.UpdateCheck, variable, version string) (*engine.UpdateItem, *control.Error) {
	i := slices.IndexFunc(check.Items, func(it engine.UpdateItem) bool { return it.Variable == variable })
	switch {
	case variable == "" && len(check.Items) == 1:
		i = 0
	case variable == "":
		return nil, invalid("the stack has %d image version variables; name the variable", len(check.Items))
	case i < 0:
		return nil, invalid("the stack has no image version variable %q", printable(variable))
	}
	item := &check.Items[i]
	if item.Current == "" || version == item.Current || (version != item.Selected && version != item.MajorAvailable) {
		return nil, invalid("the update check does not offer version %q for %s as a newer one", printable(version), printable(item.Variable))
	}
	return item, nil
}
