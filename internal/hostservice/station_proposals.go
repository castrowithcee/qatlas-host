package hostservice

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// stationCommand returns the command a control station of role may ask under name. The role is that of the account of
// the peer, so the questions about proposals and orders are out of reach for every station of the role read. They and the
// question for the backup keys are in no registry: nobody but a control station has them.
func (s *server) stationCommand(role, name string) (control.Command, bool) {
	if control.StationQuestion(name) {
		cmd, ok := s.commands.Lookup(name)
		return cmd, ok && cmd.AccessFor(nil).Class == control.ClassRead
	}
	if name == control.StationBackupKeysCommand {
		return control.Command{Class: control.ClassRead, Scope: control.ScopeHost, Handle: handler(s.stationBackupKeys(role))}, true
	}
	if role != control.StationRolePropose {
		return control.Command{}, false
	}
	handle, ok := map[string]func(*call) (any, error){
		control.StationProposeCommand:   s.stationPropose,
		control.StationWithdrawCommand:  s.stationWithdraw,
		control.StationProposalsCommand: s.stationProposals,
		control.StationDeviceCommand:    s.stationProposeDevice,
		control.StationProfileCommand:   s.stationProposeProfile,

		control.StationOrderCommand:       s.orders.run,
		control.StationOrderStatusCommand: s.orders.status,
		control.StationPermissionsCommand: s.orders.permissions,
		control.StationOrdersCommand:      s.orders.list,
	}[name]
	return control.Command{Class: control.ClassPropose, Scope: control.ScopeHost, Handle: handler(handle)}, ok
}

// notifySubmission tells the channels of the host of a proposal the store kept, from a user of the host or a control
// station. It sends nothing of its reason or content; the channels may be off.
func (s *server) notifySubmission(p proposals.Submission) {
	if s.notify != nil {
		s.notify.submit(notifier.NewProposalEvent(notifier.AreaHost, p.Kind, p.Sender, p.Station, p.Stack, p.Expires))
	}
}

// stationArgs reports whether a request of a control station for command carries arguments.
func stationArgs(command string) bool {
	switch command {
	case control.StationPairCommand, control.StationRekeyCommand, control.StationProposeCommand, control.StationWithdrawCommand,
		control.StationDeviceCommand, control.StationProfileCommand, control.StationOrderCommand, control.StationOrderStatusCommand:
		return true
	}
	return false
}

// stationAction is the log action of command: that of the same step of a user of the host for a question about
// proposals.
func (s *server) stationAction(command string) string {
	switch command {
	case control.StationBackupKeysCommand:
		return auditlog.OperationBackupKeysRead
	case control.StationOrderCommand:
		return auditlog.OperationStationOrder
	case control.StationOrderStatusCommand, control.StationOrdersCommand:
		return auditlog.OperationStationOrderStatus
	case control.StationPermissionsCommand:
		return auditlog.OperationStationPermissions
	case control.StationProposeCommand, control.StationDeviceCommand, control.StationProfileCommand:
		command = control.ProposalSubmitCommand
	case control.StationWithdrawCommand:
		command = control.ProposalWithdrawCommand
	case control.StationProposalsCommand:
		command = control.ProposalListCommand
	}
	return s.actions[command]
}

// stationPropose stores a proposal of the control station of c. The kind is fixed, and the check is the one of every
// proposal of that kind.
func (s *server) stationPropose(c *call) (any, error) {
	if len(c.args) > control.ProposalMaxBytes {
		return nil, control.NewError(control.CodeTooLarge, "a proposal may hold at most 64 KiB")
	}
	var a control.StationProposeArgs
	if control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	content, err := json.Marshal(control.ProposalHostChange{Action: a.Action, Args: a.Args, Keys: a.Keys})
	if err != nil {
		return nil, fmt.Errorf("encode the proposal: %w", err)
	}
	p, err := s.proposals.SubmitAs(control.WithPeer(context.Background(), c.uid), c.submitter(),
		control.ProposalSubmitArgs{Kind: control.ProposalKindHostChange, Content: content, Reason: a.Reason})
	if err != nil {
		return nil, err
	}
	return stationProposal(p)
}

// stationWithdraw withdraws an open proposal of the control station of c.
func (s *server) stationWithdraw(c *call) (any, error) {
	var a control.ProposalIDArgs
	if control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	p, err := s.proposals.WithdrawOwn(c.submitter(), a.ID)
	if err != nil {
		return nil, err
	}
	return stationProposal(p)
}

// stationListBytes bounds the proposals of one list, so the answer stays below control.MaxResponseBytes.
const stationListBytes = control.MaxResponseBytes - 4<<10

// stationProposals lists the proposals of the control station of c.
func (s *server) stationProposals(c *call) (any, error) {
	own, err := s.proposals.ListOwn(c.submitter())
	if err != nil {
		return nil, err
	}
	return reduceProposals(own)
}

// reduceProposals is the answer to a list of own, the newest of them that fit into stationListBytes.
func reduceProposals(own []proposals.Owned) (control.StationProposalsResult, error) {
	res := control.StationProposalsResult{Proposals: []control.StationProposal{}, Devices: true, ProfileFormat: profile.FormatVersion}
	size := 0
	for _, o := range own {
		p, err := stationProposal(o)
		if err != nil {
			return res, err
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return res, err
		}
		if size += len(raw) + 1; size > stationListBytes {
			res.More = true
			break
		}
		res.Proposals = append(res.Proposals, p)
	}
	return res, nil
}

// submitter is the control station of c as the submitter of proposals.
func (c *call) submitter() proposals.Submitter {
	return proposals.Submitter{UID: c.uid, Station: c.station}
}

// stationProposal reduces o to what the control station that submitted it may see.
func stationProposal(o proposals.Owned) (control.StationProposal, error) {
	p := control.StationProposal{ID: o.ID, State: o.State, Reason: o.Reason, Submitted: o.Submitted, Expires: o.Expires, Decided: o.Decided}
	if o.State == control.ProposalRejected {
		p.Message = o.Message
	}
	if o.Kind == control.ProposalKindStationProfile {
		return profileProposal(p, o)
	}
	var change control.ProposalHostChange
	if err := json.Unmarshal(o.Content, &change); err != nil {
		return control.StationProposal{}, fmt.Errorf("read the content of the proposal %s: %w", o.ID, err)
	}
	p.Action, p.Args = change.Action, change.Args
	if o.Kind == control.ProposalKindStationDevice {
		return deviceProposal(p)
	}
	return p, nil
}
