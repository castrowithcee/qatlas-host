package station

import (
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// SetRoute changes the ways to a coupled host. It sends nothing to the host, so it works with the purpose area off.
func (s *Station) SetRoute(a control.RouteSetArgs) (control.RouteResult, error) {
	return s.changeRoute(func(st *pairings.Store) (pairings.Pairing, error) {
		return st.SetRoute(a.Host, pairings.RouteChange{Relay: (*pairings.Relay)(a.Relay), RelayOnly: a.RelayOnly, Address: a.Address, Port: a.Port},
			stationquery.Name)
	})
}

// ClearRoute takes the way over qrelay to a coupled host away.
func (s *Station) ClearRoute(a control.RouteClearArgs) (control.RouteResult, error) {
	return s.changeRoute(func(st *pairings.Store) (pairings.Pairing, error) { return st.ClearRelay(a.Host, stationquery.Name) })
}

// changeRoute runs change under the lock of the keys, as changeGroups does.
func (s *Station) changeRoute(change func(*pairings.Store) (pairings.Pairing, error)) (control.RouteResult, error) {
	s.Hosts.KeyMu.Lock()
	defer s.Hosts.KeyMu.Unlock()
	p, err := change(pairings.Open(s.Hosts.Files))
	if err != nil {
		return control.RouteResult{}, s.routeError(err)
	}
	return control.RouteResult{Name: stationquery.Name(p), Address: p.Address, Port: p.Port, Relay: (*control.Relay)(p.Relay)}, nil
}

func (s *Station) routeError(err error) error {
	for _, known := range []struct {
		err  error
		code string
	}{{pairings.ErrRoute, control.CodeRouteInvalid}, {pairings.ErrLastRoute, control.CodeRouteLast}, {pairings.ErrRouteTaken, control.CodeRouteTaken},
		{pairings.ErrUnknownHost, control.CodeNotCoupled}} {
		if errors.Is(err, known.err) {
			return control.NewError(known.code, err.Error())
		}
	}
	return s.Internal("the way to the host cannot be changed", err)
}

// relayOf returns the checked way over qrelay of a, nil without one.
func relayOf(a control.RedeemArgs) (*pairings.Relay, error) {
	if a.Relay == nil {
		if a.RelayOnly {
			return nil, control.NewError(control.CodeRouteInvalid, "the pairing is to go over qrelay only, but names no way over it")
		}
		return nil, nil
	}
	relay := pairings.Relay(*a.Relay)
	if err := relay.Check(); err != nil {
		return nil, control.NewError(control.CodeRouteInvalid, err.Error())
	}
	return &relay, nil
}
