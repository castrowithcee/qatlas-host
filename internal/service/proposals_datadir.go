package service

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/datadir"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeStackDatadir checks a proposal of kind stack-datadir like the command checks its flags: owner and mode
// must parse, the stack must be known and have the finding data-dir-missing now. Owner and mode are stored in
// their canonical form. It creates nothing and names no directory; the approval creates those the finding lists then.
func (p *proposalHooks) normalizeStackDatadir(content json.RawMessage) (any, *control.Error) {
	var c control.ProposalStackDatadirInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields stack, owner, mode and reason only",
			control.ProposalKindStackDatadir)
	}
	if err := badReason(c.Reason); err != nil {
		return nil, err
	}
	if !backup.ValidStack(c.Stack) {
		return nil, invalid("the stack name is not valid")
	}
	out := control.ProposalStackDatadir{Stack: c.Stack, Reason: c.Reason}
	if c.Owner != "" {
		o, err := datadir.ParseOwner(c.Owner)
		if err != nil {
			return nil, invalid("%s", err)
		}
		out.Owner = o.String()
	}
	if c.Mode == "" {
		c.Mode = fmt.Sprintf("%04o", datadir.DefaultMode)
	}
	mode, err := datadir.ParseMode(c.Mode)
	if err != nil {
		return nil, invalid("%s", err)
	}
	out.Mode = fmt.Sprintf("%04o", mode)
	if p.stackKnown == nil || !p.stackKnown(c.Stack) || p.stackStatus == nil {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	st, ok := p.stackStatus(c.Stack)
	if !ok {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	if !slices.ContainsFunc(st.Findings, func(f control.FindingInfo) bool {
		return f.Kind == engine.FindingDataDirMissing && len(f.Dirs) > 0
	}) {
		return nil, invalid("the stack has no missing data directory now")
	}
	return out, nil
}
