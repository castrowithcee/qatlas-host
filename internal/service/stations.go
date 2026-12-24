package service

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"os"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// maxStationConns bounds the connections of one channel for the control stations served at once. Each channel counts
// its own, so a station never takes the place of an administrator or of a station of the other role.
const maxStationConns = 4

// stationCommand is a command on the channels for the control stations with the roles that may send it.
type stationCommand struct {
	roles []string
	control.Command
}

// stationService answers the control stations of the host: each role on its channel, from a list of commands of its
// own. The channel for administrators knows none of these commands and refuses the accounts of the stations.
type stationService struct {
	engine    string
	endpoints map[string]localipc.ServiceEndpoint
	accounts  stationkeys.Accounts
	db        admins.Database
	access    *configfile.Store[stationAccessDoc]
	commands  map[string]stationCommand
	// proposals holds the proposals of the control stations; nil answers none.
	proposals *proposals.Store
	// handovers keeps the handovers of stacks they lead, and stacks is what it knows of the stacks.
	handovers *handover.Manager
	stacks    *handoverStacks
	// preview answers what a control station asks before a move of stacks.
	preview *movePreview
	// orders runs what a control station may do without an approval.
	orders *stationOrders
	check  PeerCheck
	log    *slog.Logger
	// audit is set before run; nil records nothing.
	audit auditSink
}

func newStationService(cfg Config, db groupDB, eng *sourceSet, props *proposals.Store, g *grantService, moves *moveCheck, log *slog.Logger) *stationService {
	s := &stationService{
		engine: cfg.Engine, endpoints: cfg.StationEndpoints, check: peerCheck(cfg), log: log,
		db: db.database(), accounts: stationkeys.NewAccounts(db.database(), cfg.stationHomes, cfg.stationOwner),
		commands: map[string]stationCommand{
			control.StationStacksCommand: {[]string{control.StationRoleRead, control.StationRolePropose}, reading(stationStacks(eng, cfg.Engine))},
		},
		proposals: props, stacks: &handoverStacks{eng: eng},
	}
	now, _ := clockNows(cfg.Clock)
	s.handovers = handover.New(handover.Config{StateDir: cfg.StateDir, Rootless: rootlessEngine(cfg.Engine), Stacks: s.stacks,
		Proposals: handoverProposals{props}, Now: now, Log: log})
	s.orders = newStationOrders(cfg, eng, s.accounts, g, log)
	maps.Copy(s.commands, s.orders.commands())
	maps.Copy(s.commands, stationProposalCommands(props))
	maps.Copy(s.commands, s.handoverCommands())
	s.addMovePreview(newMovePreview(moves, cfg.Sizes, now))
	return s
}

// register opens the switch of the access in stateDir and adds the commands that read and set it to the registry of
// the channel for administrators.
func (s *stationService) register(r *control.Registry, stateDir string) (err error) {
	if s.access, err = openStationAccess(stateDir); err != nil {
		return err
	}
	s.orders.lookup, s.orders.open = r.Lookup, s.open
	return errors.Join(registerHandoverCommands(r, s.handovers), r.Register(control.StationAccessShowCommand, reading(s.handleAccessShow)),
		r.Register(control.StationAccessSetCommand, changing(s.handleAccessSet)))
}

// run opens the channels and serves them until ctx ends and the orders have too.
func (s *stationService) run(ctx context.Context) {
	s.orders.begin(ctx, &server{log: s.log, audit: s.audit})
	defer s.orders.running.Wait()
	serving := []func(context.Context){s.syncStations, s.handovers.Run}
	for _, a := range s.accounts.List {
		if ep, ok := s.endpoints[a.Role]; ok {
			serving = append(serving, func(ctx context.Context) { s.serveChannel(ctx, a.Role, ep) })
		}
	}
	backgrounds(ctx, serving...)()
}

// serveChannel serves the channel ep of role. Without its directory, which belongs to the setup, and on any failure to
// open it, the service goes on without the channel.
func (s *stationService) serveChannel(ctx context.Context, role string, ep localipc.ServiceEndpoint) {
	if _, err := os.Lstat(ep.Dir); errors.Is(err, fs.ErrNotExist) {
		s.log.Info("no channel for control stations, its folder is not set up", "role", role)
		return
	}
	l, err := ep.Listen()
	if err != nil {
		s.log.Warn("the channel for control stations cannot be opened, the service goes on without it", "role", role, "error", err.Error())
		return
	}
	srv := &server{log: s.log, audit: s.audit, limit: maxStationConns, conns: map[net.Conn]struct{}{}}
	srv.accept(ctx, l, func(ctx context.Context, conn net.Conn) { s.handle(ctx, srv, role, conn) })
}

// handle serves one connection of the channel of role: the account of that role and nobody else, root and the account
// of the other role included. The account is told by the user ID of the peer alone, again at every request.
func (s *stationService) handle(ctx context.Context, srv *server, role string, conn net.Conn) {
	start := time.Now()
	s.endRemovedStations()
	uid, err := s.check(conn)
	if err != nil {
		srv.refuse(conn, noUID, start, control.ErrNoAccess())
		return
	}
	if account, ok := s.accounts.Of(uid); !ok || account.Role != role {
		srv.refuse(conn, uid, start, control.ErrNoAccess())
		return
	}
	br := bufio.NewReaderSize(conn, 4096)
	for first := true; ; first = false {
		wait := control.IdleTimeout
		if first {
			wait = control.ReadTimeout
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		raw, err := control.ReadFrame(br, control.StationMaxFrame(role))
		start = time.Now()
		if err != nil {
			srv.readFailed(ctx, conn, uid, start, err)
			return
		}
		fields, resp, keep := s.dispatch(ctx, srv, uid, role, raw)
		if resp.Error != nil {
			srv.record(fields, start, resp.Error.Code)
		} else if !laterPiece(raw, fields.Command) {
			srv.record(fields, start, "")
		}
		if !srv.respond(conn, resp) {
			return
		}
		if !keep {
			linger(conn)
			return
		}
	}
}

// dispatch answers one request of the account of role and returns the fields of its log entry, which name the control
// station once its id has a valid form and the command once it is one of the list. A command outside the list of the
// role is refused alike whether the service knows it or not.
func (s *stationService) dispatch(ctx context.Context, srv *server, uid uint32, role string, raw []byte) (fields deploylog.Fields, resp control.Response, keep bool) {
	fields = deploylog.Fields{ClientUID: uid}
	var req control.StationRequest
	if control.DecodeStrict(raw, &req) != nil || !control.ValidStationID(req.Station) {
		return fields, errorResponse(control.NewError(control.CodeBadRequest, "request is not a valid question")), false
	}
	fields.Station = req.Station
	account, ok := s.accounts.Of(uid)
	if !ok || account.Role != role || !s.accounts.Listed(account, req.Station) {
		return fields, errorResponse(control.ErrNotAllowed()), false
	}
	if req.V != control.Version {
		return fields, errorResponse(control.NewError(control.CodeVersion, "the protocol version is not supported")), false
	}
	command, ok := s.commands[req.Command]
	if !ok || !slices.Contains(command.roles, role) {
		return fields, errorResponse(control.ErrNotAllowed()), true
	}
	if len(raw) > control.StationMaxQuestion(role, req.Command) {
		return fields, errorResponse(control.NewError(control.CodeTooLarge, "request is too large")), false
	}
	access := command.AccessFor(req.Args)
	fields.Command, fields.Class, fields.Scope = req.Command, access.Class, access.Scope
	if deploylog.ValidStack(access.Stack) {
		fields.Stack = access.Stack
	}
	if order, ok := claimedOrder(req.Args); ok && req.Command == control.StationStackOrderCommand {
		fields.Action = order.Action
	}
	if !s.open() {
		return fields, errorResponse(control.ErrStationsOff()), true
	}
	ctx = proposals.WithSubmitter(ctx, proposals.Submitter{UID: uid, Station: req.Station})
	return fields, srv.run(ctx, command.Handle, req.Args), true
}
