package hostservice

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

// stationOrders hands the orders of the control stations to the station runner and tells what they did. The host
// service never decides about an order: it neither has a key of a station nor may write what the runner checks.
type stationOrders struct {
	s      *server
	runner stationrun.Client
	gate   stationgate.Gate
	// profileDir is the folder of the assigned profiles.
	profileDir string
	// wake starts a look at the open outcomes; poll is the first wait while one still runs.
	wake chan struct{}
	poll time.Duration

	mu sync.Mutex
	// told holds the orders handed to the channels, true once every channel had its try, until the runner knows.
	told map[string]bool
	// logged holds the orders in the action log the runner does not know of yet.
	logged map[string]bool
}

func newStationOrders(cfg Config, s *server) *stationOrders {
	gate := stationgate.System()
	gate.Home = cmp.Or(cfg.stationHomes[control.StationRolePropose], gate.Home)
	gate.Owner, gate.Permissions = cfg.stationOwner, cmp.Or(cfg.stationPermissions, gate.Permissions)
	gate.Now = func() time.Time { return s.now() }
	return &stationOrders{s: s, profileDir: cmp.Or(cfg.profileDir, profile.Dir), runner: stationrun.Client{Socket: cfg.stationRunnerSocket, NetSocket: cfg.stationRunnerNetSocket}, gate: gate, wake: make(chan struct{}, 1),
		poll: cmp.Or(cfg.orderPoll, time.Second), told: map[string]bool{}, logged: map[string]bool{}}
}

// run hands the signed order of the control station of c to the station runner of its action as it came.
func (o *stationOrders) run(c *call) (any, error) {
	var a control.StationOrderArgs
	if control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	state, err := o.runner.Run(context.Background(), c.station, a.Order, []byte(a.Profile))
	var refused *stationrun.Error
	switch {
	case errors.As(err, &refused):
		return nil, orderError(refused.Code)
	case errors.Is(err, stationrun.ErrNotSent):
		o.s.log.Warn("the station runner cannot be reached", "error", err.Error())
		return nil, orderError(control.CodeOrderUnavailable)
	}
	o.look()
	if err != nil {
		o.s.log.Warn("the station runner did not answer an order", "error", err.Error())
		return nil, orderError(control.CodeOrderUnclear)
	}
	return state, nil
}

// orderError is the refusal of an order with a code of the runner, which ran nothing.
func orderError(code string) error {
	e, ok := control.ErrOrder(code)
	if !ok {
		e, _ = control.ErrOrder(control.CodeOrderUnavailable)
	}
	return e
}

// status tells how an order of the control station of c stands.
func (o *stationOrders) status(c *call) (any, error) {
	var a control.StationOrderStatusArgs
	if control.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	state, err := o.runner.State(context.Background(), c.station, a.Number)
	var refused *stationrun.Error
	if errors.As(err, &refused) && refused.Code == control.CodeOrderUnknown {
		return nil, orderError(refused.Code)
	}
	if err != nil {
		return nil, err
	}
	o.addProposals(c, map[string]*control.StationProfileRun{state.Number: state.Profile})
	return state, nil
}

// list tells the latest orders of the control station of c.
func (o *stationOrders) list(c *call) (any, error) {
	res, err := o.runner.List(context.Background(), c.station)
	if err != nil {
		o.s.log.Warn("the station runner did not list orders", "error", err.Error())
		return nil, orderError(control.CodeOrderUnavailable)
	}
	runs := map[string]*control.StationProfileRun{}
	for _, order := range res.Orders {
		runs[order.Number] = order.Profile
	}
	o.addProposals(c, runs)
	return res, nil
}

// permissions lists what the control station of c may run without an approval right now. It is for display: the runner
// decides about each order itself.
func (o *stationOrders) permissions(c *call) (any, error) {
	held, err := o.gate.List()
	if err != nil {
		return nil, err
	}
	res := control.StationPermissionsResult{Groups: []control.StationPermission{}}
	for _, h := range held {
		actions := stationperms.Actions(h.Group)
		if h.Station != c.station || h.State != stationgate.StateValid || len(actions) == 0 {
			continue
		}
		p := control.StationPermission{Group: h.Group, Actions: actions}
		if h.Expires != "" {
			end, err := stationperms.ParseDate(h.Expires)
			if err != nil {
				return nil, err
			}
			p.Expires = &end
		}
		res.Groups = append(res.Groups, p)
	}
	return res, nil
}
