package station

import (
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

// Withdraw withdraws a proposal of this station on a coupled host.
func (s *Station) Withdraw(a control.ControlWithdrawArgs, named func(id string)) (control.StationProposal, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationProposal{}, err
	}
	return s.Hosts.Withdraw(p, a.ID)
}

// Proposals lists the proposals of this station on a coupled host.
func (s *Station) Proposals(a control.ControlProposalsArgs, named func(id string)) (control.StationProposalsResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationProposalsResult{}, err
	}
	return s.Hosts.Proposals(p)
}
