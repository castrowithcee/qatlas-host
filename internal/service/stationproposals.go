package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// stationSyncEvery is how often the service ends the proposals of control stations that are no longer coupled.
const stationSyncEvery = 15 * time.Second

// stationProposalCommands are the commands for the proposals of a control station of the role propose, which send
// the proposals of the kind stack-action of that station only. The store belongs to the service.
func stationProposalCommands(store *proposals.Store) map[string]stationCommand {
	propose := []string{control.StationRolePropose}
	return map[string]stationCommand{
		control.StationStackProposeCommand:   {propose, inStack(proposing(stationStackPropose(store)), stackField)},
		control.StationStackWithdrawCommand:  {propose, proposing(stationStackWithdraw(store))},
		control.StationStackProposalsCommand: {propose, proposing(stationStackProposals(store))},
	}
}

// stationStackPropose stores a proposal of the control station of the request. The kind is fixed, and the check is the
// one of every proposal of that kind, with the action update open to a control station.
func stationStackPropose(store *proposals.Store) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.StationStackProposeArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		if !slices.Contains(control.StationStackActions, a.Action) {
			return nil, control.NewError(control.CodeInvalid, "the action must be one of restart, update, deploy")
		}
		content, err := json.Marshal(control.ProposalStackAction{Stack: a.Stack, Action: a.Action, Reason: a.Reason})
		if err != nil {
			return nil, fmt.Errorf("encode the proposal: %w", err)
		}
		p, err := store.SubmitAs(ctx, proposals.SubmitterOf(ctx),
			control.ProposalSubmitArgs{Kind: control.ProposalKindStackAction, Content: content, Reason: a.Reason})
		if err != nil {
			return nil, err
		}
		return stationStackProposal(p)
	}
}

// stationStackWithdraw withdraws an open proposal of the control station of the request.
func stationStackWithdraw(store *proposals.Store) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.StationStackWithdrawArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		by := proposals.SubmitterOf(ctx)
		// The proposal of a handover ends with the handover alone.
		own, err := store.ListOwn(by)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(own, func(o proposals.Owned) bool { return o.ID == a.ID && o.Kind == control.ProposalKindStackAction }) {
			return nil, control.NewError(control.CodeNotFound, "no such proposal")
		}
		p, err := store.WithdrawOwn(by, a.ID)
		if err != nil {
			return nil, err
		}
		return stationStackProposal(p)
	}
}

// stationStackProposals lists the proposals of the control station of the request.
func stationStackProposals(store *proposals.Store) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		if err := decodeArgs(raw, &struct{}{}); err != nil {
			return nil, err
		}
		own, err := store.ListOwn(proposals.SubmitterOf(ctx))
		if err != nil {
			return nil, err
		}
		res := control.StationStackProposalsResult{Proposals: []control.StationStackProposal{}}
		for _, o := range own {
			if o.Kind != control.ProposalKindStackAction {
				continue
			}
			p, err := stationStackProposal(o)
			if err != nil {
				return nil, err
			}
			res.Proposals = append(res.Proposals, p)
		}
		return res.Bounded(), nil
	}
}

// stationStackProposal reduces o to what the control station that submitted it may see.
func stationStackProposal(o proposals.Owned) (control.StationStackProposal, error) {
	var c control.ProposalStackAction
	if err := json.Unmarshal(o.Content, &c); err != nil {
		return control.StationStackProposal{}, fmt.Errorf("read the content of the proposal %s: %w", o.ID, err)
	}
	p := control.StationStackProposal{ID: o.ID, State: o.State, Stack: c.Stack, Action: c.Action, Reason: o.Reason,
		Submitted: o.Submitted, Expires: o.Expires, Decided: o.Decided}
	if o.State == control.ProposalRejected {
		p.Message = o.Message
	}
	return p, nil
}

// endRemovedStations ends the proposals, the handovers and the grants of every control station of the role propose that has some of its
// own and no key in the key file any more, so a station that gets the same id later neither sees nor withdraws them and starts without a grant. A key
// file that cannot be read safely ends nothing, a missing one lists none. The file is read only when a station has any.
func (s *stationService) endRemovedStations() {
	if s.proposals == nil {
		return
	}
	ids, err := s.proposals.Stations()
	if handovers := s.handovers.Any(); (err != nil || len(ids) == 0) && !handovers && !s.orders.grants.hasStations() {
		return
	}
	var listed []string
	for _, a := range s.accounts.List {
		if a.Role != control.StationRolePropose {
			continue
		}
		keys, _, err := s.accounts.KeysOrNone(a)
		if err != nil {
			return
		}
		for _, k := range keys {
			listed = append(listed, k.ID)
		}
	}
	gone := func(id string) bool { return !slices.Contains(listed, id) }
	err = errors.Join(s.handovers.EndStations(gone), s.orders.grants.endStations(func(g control.Grant) bool {
		return gone(g.Station) || s.orders.coupledAgain(g)
	}))
	for _, id := range ids {
		if gone(id) {
			err = errors.Join(err, s.proposals.EndStation(id))
		}
	}
	if err != nil {
		s.log.Warn("the proposals, handovers and grants of a removed control station could not be ended", "error", err.Error())
	}
}

// syncStations ends removed stations now and at every stationSyncEvery until ctx ends.
func (s *stationService) syncStations(ctx context.Context) {
	s.endRemovedStations()
	t := time.NewTicker(stationSyncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.endRemovedStations()
		}
	}
}
