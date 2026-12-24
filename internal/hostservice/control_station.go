package hostservice

import (
	"cmp"
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

// newStation is this host as a control station, with its state in the files of the state folder.
func (s *server) newStation(cfg Config, log *slog.Logger) *station.Station {
	areaFile := cmp.Or(cfg.areaFile, areas.FilePath)
	areaOn := func() bool {
		on, _, err := areas.Enabled(areaFile, areas.Control, func() bool { return false })
		return err == nil && on
	}
	return &station.Station{Now: s.now, Internal: s.stationInternal, Background: true, MoveTimer: cfg.moveTimer, Hosts: &hostwatch.Watch{Files: pairings.Folder(cfg.StateDir), AreaOn: areaOn,
		Log: log, KeyMu: &s.keyMu, Swapped: s.recordSwap, NewTick: cmpTicker(cfg.hostsTicker)}}
}

// startStation runs the rounds over the coupled hosts and the moves of stacks until ctx ends; the returned function waits
// for both.
func (s *server) startStation(ctx context.Context) (wait func()) {
	hosts := s.station.Hosts.Start(ctx)
	moves := make(chan struct{})
	go func() { defer close(moves); s.station.RunMoves(ctx) }()
	return func() { <-moves; hosts() }
}

// stationInternal logs the cause and returns the fixed answer of an internal error.
func (s *server) stationInternal(what string, err error) error {
	s.log.Error(what, slog.String("error", err.Error()))
	return control.NewError(control.CodeInternal, what+"; see the log of the host service")
}

// recordSwap records that the host of p took the current key, with the id this instance has there.
func (s *server) recordSwap(p pairings.Pairing, start time.Time) {
	if control.ValidStationID(p.ID) {
		s.record(auditlog.Fields{ClientUID: uint32(os.Getuid()), Action: auditlog.OperationControlRekey, Station: p.ID}, start, "")
	}
}

// controlHosts answers control.hosts from the results in memory, after a round when asked to refresh.
func (s *server) controlHosts(c *call) (any, error) {
	var a control.HostsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.Hosts.Hosts(a.Refresh)
}

// controlRedeem couples this host to the host that made the token, as a control station. The entry of the action log
// names the id of the station and the result, never the token.
func (s *server) controlRedeem(c *call) (any, error) {
	var a control.RedeemArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	tok, err := station.ReadToken(a.Token)
	if err != nil {
		return nil, err
	}
	c.station = tok.ID
	return s.station.Redeem(context.Background(), tok, a)
}

// controlRekey swaps the key of this instance on every coupled host.
func (s *server) controlRekey(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	return s.station.Rekey()
}

// controlGroupSet puts the hosts into a group of this station, or out of any group.
func (s *server) controlGroupSet(c *call) (any, error) {
	var a control.GroupSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if len(a.Hosts) == 0 {
		return nil, badRequest()
	}
	return struct{}{}, s.station.SetGroup(a)
}

// controlGroupRename renames a group of this station.
func (s *server) controlGroupRename(c *call) (any, error) {
	var a control.GroupRenameArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return struct{}{}, s.station.RenameGroup(a)
}

// controlRouteSet changes the ways to a coupled host.
func (s *server) controlRouteSet(c *call) (any, error) {
	var a control.RouteSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.SetRoute(a)
}

// controlRouteClear takes the way over qrelay to a coupled host away.
func (s *server) controlRouteClear(c *call) (any, error) {
	var a control.RouteClearArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.ClearRoute(a)
}

// controlPropose submits a proposal to a coupled host. The entry of the action log names the id this host has there.
func (s *server) controlPropose(c *call) (any, error) {
	var a control.ControlProposeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if err := checkRecipeElsewhere(a.Recipe, a.Settings, a.Configure); err != nil {
		return nil, err
	}
	return s.station.ProposeChange(a, c.atStation)
}

// controlWithdraw withdraws a proposal of this host on a coupled host.
func (s *server) controlWithdraw(c *call) (any, error) {
	var a control.ControlWithdrawArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.WithdrawChange(a, c.atStation)
}

// controlProposals lists the proposals of this host on a coupled host.
func (s *server) controlProposals(c *call) (any, error) {
	var a control.ControlProposalsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.Proposals(a, c.atStation)
}

// controlPermissions asks a coupled host what it permits this host.
func (s *server) controlPermissions(c *call) (any, error) {
	var a control.ControlPermissionsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.Permissions(a, c.atStation)
}

// controlStationKey names the key of this host that a coupled host holds.
func (s *server) controlStationKey(c *call) (any, error) {
	var a control.ControlPermissionsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.StationKey(a, c.atStation)
}

// controlOrder signs an order for a coupled host and sends it once.
func (s *server) controlOrder(c *call) (any, error) {
	var a control.ControlOrderArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if err := checkRecipeElsewhere(a.Recipe, a.Settings, a.Configure); err != nil {
		return nil, err
	}
	return s.station.Order(a, c.atStation)
}

// checkRecipeElsewhere keeps a secret or a setting that cannot work from leaving this host, also from a caller that did
// not check it.
func checkRecipeElsewhere(name string, settings []string, configure bool) error {
	if name == "" {
		return nil
	}
	if err := recipes.CheckElsewhereSettings(name, settings, configure); err != nil {
		return control.NewError(control.CodeInvalid, err.Error())
	}
	return nil
}

// controlOrderStatus asks a coupled host how an order of this host stands.
func (s *server) controlOrderStatus(c *call) (any, error) {
	var a control.ControlOrderStatusArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.OrderStatus(a, c.atStation)
}

// controlOrders asks a coupled host for the latest orders of this host.
func (s *server) controlOrders(c *call) (any, error) {
	var a control.ControlPermissionsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.Orders(a, c.atStation)
}

// atStation names the id of this host on a coupled host in the entry of the action log.
func (c *call) atStation(id string) { c.station = id }

// controlBackupKeys shows root the backup keys this station keeps of its hosts.
func (s *server) controlBackupKeys(c *call) (any, error) {
	var a control.ControlBackupKeysArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.station.BackupKeys(a)
}
