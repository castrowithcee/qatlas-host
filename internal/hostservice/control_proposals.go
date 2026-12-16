package hostservice

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// coupled returns the pairing of the host called name for a question about proposals. The entry of c names the id this
// host has there.
func (s *server) coupled(c *call, name string) (pairings.Pairing, error) {
	p, err := s.hosts.Coupled(name)
	if control.ValidStationID(p.ID) {
		c.station = p.ID
	}
	return p, err
}

// controlPropose submits a proposal to a coupled host.
func (s *server) controlPropose(c *call) (any, error) {
	var a control.ControlProposeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	p, err := s.coupled(c, a.Host)
	if err != nil {
		return nil, err
	}
	return s.hosts.Propose(p, a)
}

// controlWithdraw withdraws a proposal of this host on a coupled host.
func (s *server) controlWithdraw(c *call) (any, error) {
	var a control.ControlWithdrawArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	p, err := s.coupled(c, a.Host)
	if err != nil {
		return nil, err
	}
	return s.hosts.Withdraw(p, a.ID)
}

// controlProposals lists the proposals of this host on a coupled host.
func (s *server) controlProposals(c *call) (any, error) {
	var a control.ControlProposalsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	p, err := s.coupled(c, a.Host)
	if err != nil {
		return nil, err
	}
	return s.hosts.Proposals(p)
}
