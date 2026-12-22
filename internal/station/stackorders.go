package station

import "github.com/castrowithcee/qatlas-host/internal/control"

// StackAllowed asks a coupled host what this station may run on its stacks without an approval. named gets the id this
// station has there, as for a proposal.
func (s *Station) StackAllowed(a control.ControlPermissionsArgs, named func(id string)) (control.StationStackAllowedResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationStackAllowedResult{}, err
	}
	return s.Hosts.StackAllowed(p)
}

// StackOrder signs an order for a stack of a coupled host and sends it once.
func (s *Station) StackOrder(a control.ControlStackOrderArgs, named func(id string)) (control.StationOrderResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationOrderResult{}, err
	}
	return s.Hosts.SendStackOrder(p, a)
}

// StackOrderStatus asks a coupled host how an order of this station for a stack stands.
func (s *Station) StackOrderStatus(a control.ControlStackOrderStatusArgs, named func(id string)) (control.StationOrderResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationOrderResult{}, err
	}
	return s.Hosts.StackOrderStatus(p, a.Engine, a.Number)
}

// StackOrders asks a coupled host for the latest orders of this station for stacks.
func (s *Station) StackOrders(a control.ControlPermissionsArgs, named func(id string)) (control.StationStackOrdersResult, error) {
	p, err := s.coupled(a.Host, named)
	if err != nil {
		return control.StationStackOrdersResult{}, err
	}
	return s.Hosts.StackOrders(p)
}
