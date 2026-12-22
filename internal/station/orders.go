package station

import "github.com/castrowithcee/qatlas-host/internal/control"

// Permissions asks a coupled host what it lets this station run without an approval. named gets the id this station has
// there, as for a proposal.
func (s *Station) Permissions(a control.ControlPermissionsArgs, named func(id string)) (control.StationPermissionsResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationPermissionsResult{}, err
	}
	return s.Hosts.Permissions(p)
}

// StationKey names the key the pairing with a coupled host uses, without asking it.
func (s *Station) StationKey(a control.ControlPermissionsArgs, named func(id string)) (control.ControlStationKeyResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.ControlStationKeyResult{}, err
	}
	return control.ControlStationKeyResult{KeyFingerprint: p.KeyFingerprint}, nil
}

// Order signs an order for a coupled host and sends it once.
func (s *Station) Order(a control.ControlOrderArgs, named func(id string)) (control.StationOrderResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationOrderResult{}, err
	}
	return s.Hosts.SendOrder(p, a)
}

// OrderStatus asks a coupled host how an order of this station stands.
func (s *Station) OrderStatus(a control.ControlOrderStatusArgs, named func(id string)) (control.StationOrderResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationOrderResult{}, err
	}
	return s.Hosts.OrderStatus(p, a.Number)
}

// Orders asks a coupled host for the latest orders of this station.
func (s *Station) Orders(a control.ControlPermissionsArgs, named func(id string)) (control.StationOrdersResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationOrdersResult{}, err
	}
	return s.Hosts.Orders(p)
}
