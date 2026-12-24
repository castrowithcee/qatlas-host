package hostservice

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// stationProposeDevice stores the proposal of the control station of c to give another device access. It changes no key
// file: only root does, once a person approved, and checks all of this again.
func (s *server) stationProposeDevice(c *call) (any, error) {
	if len(c.args) > control.ProposalMaxBytes {
		return nil, control.NewError(control.CodeTooLarge, "a proposal may hold at most 64 KiB")
	}
	var a control.StationDeviceArgs
	if control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	if err := checkDevice(a); err != nil {
		return nil, err
	}
	recipient, err := s.proposingRecipient(c.station)
	if err != nil {
		return nil, err
	}
	if recipient == "" {
		a.Escrow = ""
	}
	if err := s.deviceFree(a.Name, a.Key); err != nil {
		return nil, err
	}
	admission := hostproposal.Device{ID: a.Name, Role: a.Role, Key: a.Key, By: c.station, Recipient: a.Escrow}
	content, err := json.Marshal(control.ProposalHostChange{Action: hostproposal.DeviceAction, Args: admission.Args()})
	if err != nil {
		return nil, fmt.Errorf("encode the proposal: %w", err)
	}
	p, err := s.proposals.SubmitAs(control.WithPeer(context.Background(), c.uid), c.submitter(),
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationDevice, Content: content, Reason: a.Reason})
	if err != nil {
		return nil, err
	}
	return stationProposal(p)
}

// checkDevice checks the form of a; a refusal never repeats what a carried.
func checkDevice(a control.StationDeviceArgs) error {
	_, role := control.StationAccountOf(a.Role)
	switch {
	case !control.ValidStationID(a.Name):
		return proposals.Invalid("the name of the device must have 1 to 32 lowercase letters, digits and dashes and start with a letter or digit")
	case !role:
		return proposals.Invalid("the role of a device is %s or %s", control.StationRoleRead, control.StationRolePropose)
	case !stationkeys.ValidEd25519(a.Key):
		return proposals.Invalid("the key of the device is no ssh-ed25519 public key")
	case a.Escrow != "" && !keyescrow.ValidRecipient(a.Escrow):
		return proposals.Invalid("the recipient of the backup keys is not valid")
	}
	return nil
}

// proposingRecipient returns the recipient of the backup keys in the one line of the station id of the role propose,
// empty for a station that keeps none.
func (s *server) proposingRecipient(id string) (string, error) {
	i := slices.IndexFunc(s.stations.List, func(a stationkeys.Account) bool { return a.Role == control.StationRolePropose })
	if i < 0 {
		return "", control.ErrNotAllowed()
	}
	keys, _, err := s.stations.Keys(s.stations.List[i])
	own := slices.DeleteFunc(keys, func(k stationkeys.Key) bool { return k.ID != id })
	if err != nil || len(own) != 1 {
		return "", control.ErrNotAllowed()
	}
	recipient, ok := own[0].Paired(control.StationRolePropose)
	if !ok {
		return "", proposals.Invalid("this host holds the line of the control station in another form than it writes; an administrator of the host has to change it")
	}
	return recipient, nil
}

// deviceFree refuses a name or key that a station or an invitation of any role has.
func (s *server) deviceFree(name, key string) error {
	for _, a := range s.stations.List {
		keys, invs, err := s.stations.KeysOrNone(a)
		switch {
		case err != nil:
			s.log.Warn("the key file of the control stations cannot be read", "role", a.Role, "error", err.Error())
			return control.NewError(control.CodeInternal, "internal error")
		case holdsKey(keys, invs, key):
			return proposals.Invalid("this host already holds the key of the device")
		case slices.ContainsFunc(keys, func(k stationkeys.Key) bool { return k.ID == name }),
			slices.ContainsFunc(invs, func(i stationkeys.Invitation) bool { return i.ID == name }):
			return proposals.Invalid("the name of the device is taken on this host; choose another one")
		}
	}
	return nil
}

// normalizeDeviceProposal checks a proposal of ProposalKindStationDevice, which only the control station by submits: a
// user of the host, and so every agent on it, has no way to it.
func normalizeDeviceProposal(check hostproposal.Checker, by string, content json.RawMessage) (any, *control.Error) {
	if by == "" {
		return nil, proposals.Invalid("a proposal of the kind %s comes from a control station, not from a user of the host", control.ProposalKindStationDevice)
	}
	var c control.ProposalHostChange
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, proposals.Invalid("the content of the %s proposal is not valid", control.ProposalKindStationDevice)
	}
	a, err := check.CheckDevice(by, c.Action, c.Args, c.Keys)
	if err != nil {
		return nil, proposals.Invalid("%s", proposals.Printable(err.Error()))
	}
	return control.ProposalHostChange{Action: c.Action, Args: a.Args()}, nil
}

// deviceProposal puts the device of the proposal p in the place of the arguments of its change.
func deviceProposal(p control.StationProposal) (control.StationProposal, error) {
	a, err := hostproposal.ParseDevice(p.Args)
	if err != nil {
		return p, fmt.Errorf("read the device of the proposal %s: %w", p.ID, err)
	}
	p.Args = []string{a.ID, a.Role}
	p.Device = &control.StationDevice{Name: a.ID, Fingerprint: a.Fingerprint(), Role: a.Role, KeepsBackupKeys: a.Recipient != ""}
	return p, nil
}

// gateStationApproval lets allowed refuse the approval of an open proposal of a kind of fromStationOnly. Every other
// kind, and a proposal that approve refuses in its own words, passes unchanged.
func gateStationApproval(approve, show control.Handler, allowed func(control.ProposalShowResult) error) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.ProposalApproveArgs
		if json.Unmarshal(raw, &a) == nil {
			showArgs, _ := json.Marshal(control.ProposalIDArgs{ID: a.ID})
			if res, err := show(ctx, showArgs); err == nil {
				if shown, ok := res.(control.ProposalShowResult); ok && fromStationOnly(shown.Kind) && shown.State == control.ProposalOpen {
					if err := allowed(shown); err != nil {
						return nil, err
					}
				}
			}
		}
		return approve(ctx, raw)
	}
}

// stationApproval refuses the approval of the proposal p of a kind of fromStationOnly unless the very coupling that
// proposed it still exists. A station that is only gone, or has another role now, is refused by root, which reads the key
// file itself.
func (s *server) stationApproval(p control.ProposalShowResult) error {
	own, err := s.proposals.ListOwn(proposals.Submitter{UID: p.SubmitterUID, Station: p.Station})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(own, func(o proposals.Owned) bool { return o.ID == p.ID }) {
		return proposals.Invalid("the control station that made the proposal was removed since; reject the proposal")
	}
	if p.Kind != control.ProposalKindStationDevice {
		return nil
	}
	return s.deviceApproval(p)
}

// deviceApproval refuses the device p when its name or key is taken by now, and takes the proposals of an earlier station
// of its name away from the new one.
func (s *server) deviceApproval(p control.ProposalShowResult) error {
	var c control.ProposalHostChange
	if err := json.Unmarshal(p.Content, &c); err != nil {
		return fmt.Errorf("read the content of the proposal %s: %w", p.ID, err)
	}
	a, err := hostproposal.ParseDevice(c.Args)
	if err != nil {
		return fmt.Errorf("read the device of the proposal %s: %w", p.ID, err)
	}
	if err := s.deviceFree(a.ID, a.Key); err != nil {
		return err
	}
	return s.proposals.EndStation(a.ID)
}
