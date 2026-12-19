package station

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// coupled returns the pairing of the host called name for a question about proposals. named gets the id this station has
// there, also when the question is refused.
func (s *Station) coupled(name string, named func(id string)) (pairings.Pairing, error) {
	p, err := s.Hosts.Coupled(name)
	if control.ValidStationID(p.ID) {
		named(p.ID)
	}
	return p, err
}

// Propose submits a proposal to a coupled host. named gets the id this station has there, as below.
func (s *Station) Propose(a control.ControlProposeArgs, named func(id string)) (control.StationProposal, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationProposal{}, err
	}
	return s.Hosts.Propose(p, a)
}

// ProposeChange submits a proposal to a coupled host: a StationStackProposal for a change of a stack, else a StationProposal.
func (s *Station) ProposeChange(a control.ControlProposeArgs, named func(id string)) (any, error) {
	if a.Stack != "" {
		return s.ProposeStack(a, named)
	}
	return s.Propose(a, named)
}

// WithdrawChange withdraws a proposal of this station on a coupled host: a StationStackProposal for an id of a deploy
// service, else a StationProposal.
func (s *Station) WithdrawChange(a control.ControlWithdrawArgs, named func(id string)) (any, error) {
	if strings.HasPrefix(a.ID, control.DeployProposalIDPrefix) {
		return s.WithdrawStack(a, named)
	}
	return s.Withdraw(a, named)
}

// ProposeStack submits a proposal for a stack to a coupled host, whose deploy service of the engine keeps it.
func (s *Station) ProposeStack(a control.ControlProposeArgs, named func(id string)) (control.StationStackProposal, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationStackProposal{}, err
	}
	return s.Hosts.ProposeStack(p, a)
}

// WithdrawStack withdraws a proposal for a stack of this station on a coupled host.
func (s *Station) WithdrawStack(a control.ControlWithdrawArgs, named func(id string)) (control.StationStackProposal, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationStackProposal{}, err
	}
	return s.Hosts.WithdrawStack(p, a.Engine, a.ID)
}

// Withdraw withdraws a proposal of this station on a coupled host.
func (s *Station) Withdraw(a control.ControlWithdrawArgs, named func(id string)) (control.StationProposal, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationProposal{}, err
	}
	return s.Hosts.Withdraw(p, a.ID)
}

// Proposals lists the proposals of this station on a coupled host, those of the host and those for its stacks, asked at
// the same time. A host that cannot say which stacks it has proposals for leaves the first list whole.
func (s *Station) Proposals(a control.ControlProposalsArgs, named func(id string)) (control.ControlProposalsResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.ControlProposalsResult{}, err
	}
	var stacks control.StationStackProposalsResult
	var stacksErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		stacks, stacksErr = s.Hosts.StackProposals(p)
	}()
	host, err := s.Hosts.Proposals(p)
	<-done
	if err != nil {
		return control.ControlProposalsResult{}, err
	}
	res := control.ControlProposalsResult{StationProposalsResult: host, StackProposals: []control.StationStackProposal{}}
	if stacksErr != nil {
		res.StacksUnavailable = true
		return res, nil
	}
	res.StackProposals, res.StackMore, res.StackUnanswered = stacks.Proposals, stacks.More, stacks.Unanswered
	return res, nil
}
