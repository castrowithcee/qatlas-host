// Package hostservice is the host service: a small service that runs as the system user qhost without root and
// without access to the container engine. It serves root and the administrators of the service group, checks
// the administrator right in the group database on every request, and keeps the action log as a hash chain in
// its state directory; it is the only writer of that log. It also keeps the proposals of changes of the host,
// which it checks without touching the host. It knows no package of the deploy part and never talks to the
// container engine. It keeps the notification channels of the host with their credentials, in a vault once an
// administrator set one up, and delivers to them, without any deploy instance, also the events the deploy
// instances drop for it.
package hostservice

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// DefaultStateDir is the state directory of the host service under systemd's StateDirectory convention.
const DefaultStateDir = "/var/lib/qhost"

// LogDir is the directory of the action log inside the state directory stateDir.
func LogDir(stateDir string) string { return filepath.Join(stateDir, "logs") }

// maxConns bounds the connections served at once; further ones are closed unanswered.
const maxConns = 8

// noUID stands in for the user of a peer whose credentials could not be read.
const noUID = ^uint32(0)

// StatusResult answers control.StatusCommand.
type StatusResult struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
}

// Config is what Run needs from its caller.
type Config struct {
	// Version is reported by the status command.
	Version string
	// Endpoint is the channel to listen on; control.HostEndpoint() in production.
	Endpoint localipc.ServiceEndpoint
	// StationEndpoint is the channel of the control stations; nil means none. control.StationEndpoint() in
	// production.
	StationEndpoint *localipc.ServiceEndpoint
	// StateDir is the state directory; it is created when missing. DefaultStateDir in production.
	StateDir string
	// GroupFile and PasswdFile are the group database of the administrator check; empty means /etc/group and
	// /etc/passwd.
	GroupFile, PasswdFile string
	// Now returns the current time; nil means the system clock.
	Now func() time.Time
	// History is the configuration of the usage history; nil means the settings file in the state directory,
	// which falls back to usagehistory.DefaultConfig() when it is missing.
	History *usagehistory.Config
	// CredentialsDir is the folder of the credentials systemd passes, $CREDENTIALS_DIRECTORY; empty means none.
	CredentialsDir string
	// InstanceEvents holds the drop folders of the deploy instances, whose events go to the channels of the host;
	// empty turns the pickup off. eventdrop.DefaultRoot in production.
	InstanceEvents string
	// RebootCheck tells whether the host needs a restart; nil turns the watch for it off.
	RebootCheck func() (RebootState, error)

	// HookSetUp tells whether the webhook receiver is set up, by the unit file the setup writes, which everybody may
	// read; nil means it is not.
	HookSetUp func() bool
	// Hooks lists the webhooks the receiver has, as ID, stack and instance without any hash, from its configuration,
	// which everybody may read; nil means it has none.
	Hooks func() ([]control.ProposalHookRemove, error)

	// stationHome and stationOwner are the home of the control station account and the owner of its key file;
	// empty and 0 mean control.StationHome and root. Tests set them.
	stationHome  string
	stationOwner uint32
	// peerUID returns the user of a peer; nil means the user the kernel reports. Tests set it.
	peerUID func(net.Conn) (uint32, error)
	// history replaces the clock-driven parts of the usage history. Tests set it.
	history historyHooks
	// usage is where the load of the host is read, ticker the clock of a stream and inviteTicker that of the sweep
	// of expired invitations; nil means the machine and time.NewTicker. Tests set them.
	usage                *usage.Source
	ticker, inviteTicker func(time.Duration) (<-chan time.Time, func())
	// sampler returns a sampler of network and GPUs; nil means the one of the kit. Tests set it.
	sampler func() sampler
	// notifySender replaces the senders of the notification kit. Tests set it.
	notifySender notifier.Sender
	// helperSocket is the socket of the root helper; empty means roothelper.DefaultSocket. Tests set it.
	helperSocket string
	// vaultWorkFactor lowers the cost of a new passphrase of the vault; 0 is the default of the kit. Tests set it.
	vaultWorkFactor int
	// recipes replaces the recipes of this build. Tests set it.
	recipes *recipe.Registry
}

// Run serves the channel until ctx ends.
func Run(ctx context.Context, log *slog.Logger, cfg Config) error {
	if cfg.StateDir == "" {
		return errors.New("a state directory is required")
	}
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		return fmt.Errorf("prepare the state directory: %w", err)
	}
	// secrets collects every credential of the store, so no line of the service log carries one.
	secrets := &redact.Redactor{}
	log = slog.New(redactHandler{next: log.Handler(), r: secrets})
	audit, err := auditlog.Open(LogDir(cfg.StateDir))
	if err != nil {
		return err
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	s := newServer(cfg, log, audit, now)
	store := proposals.New(cfg.StateDir, cmp.Or(cfg.PasswdFile, admins.DefaultPasswdFile), now, log, normalizeProposal(hostproposal.Default(), s.commandSwitch.Enabled, s.channelKnown, cfg.HookSetUp, cfg.Hooks),
		proposals.IDPrefix(control.HostProposalIDPrefix))
	if s.commands, s.actions, err = s.registry(store); err != nil {
		return err
	}
	l, err := cfg.Endpoint.ListenWith(localipc.ListenOptions{Refused: s.refused})
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	// Opening the credential store sweeps the leftovers of an interrupted write, so it waits for the lock of
	// the channel, which keeps a second service away.
	s.vault = openVault(cfg, secrets, log)
	defer s.startNotify(ctx, cfg, secrets, now)()
	hist := s.newHistory(log, cfg, now)
	s.history, s.now = hist, now
	histDone := make(chan struct{})
	go func() { defer close(histDone); hist.run(ctx) }()
	log.Info("host service started")
	sweepDone := s.startSweep(ctx)
	stationsDone := s.serveStations(ctx, cfg.StationEndpoint)
	s.serve(ctx, l, false)
	stationsDone()
	sweepDone()
	<-histDone
	log.Info("host service stopped")
	return nil
}

// newServer builds the server of Run with the defaults of what cfg leaves out.
func newServer(cfg Config, log *slog.Logger, audit auditLogger, now func() time.Time) *server {
	peer := cfg.peerUID
	if peer == nil {
		peer = localipc.PeerUID
	}
	s := &server{
		version: cfg.Version, started: now().UTC(), log: log, peer: peer, audit: audit,
		logDir: LogDir(cfg.StateDir), stateDir: cfg.StateDir, commandSwitch: proposals.NewCommandSwitch(cfg.StateDir), historyCfg: usagehistory.NewSettings(cfg.StateDir), usageSource: usage.NewSource(),
		ticker: cfg.ticker, inviteTicker: cfg.inviteTicker, newSampler: cfg.sampler,
		db:          admins.Database{Group: cfg.GroupFile, Passwd: cfg.PasswdFile},
		conns:       map[net.Conn]bool{},
		stationHome: cmp.Or(cfg.stationHome, control.StationHome), stationOwner: cfg.stationOwner,
	}
	s.recipes = cmp.Or(cfg.recipes, recipes.Default())
	s.helper = roothelper.Client{Socket: cfg.helperSocket}
	if cfg.usage != nil {
		s.usageSource = *cfg.usage
	}
	if s.ticker == nil {
		s.ticker = realTicker
	}
	if s.newSampler == nil {
		s.newSampler = newKitSampler
	}
	s.hub = usageHub{s: s}
	return s
}

// auditLogger is where the server records requests; *auditlog.Logger satisfies it.
type auditLogger interface {
	Append(auditlog.Fields) error
}

type server struct {
	version  string
	started  time.Time
	log      *slog.Logger
	peer     func(net.Conn) (uint32, error)
	audit    auditLogger
	logDir   string
	stateDir string
	// commandSwitch is nil only in tests that never call a command.
	commandSwitch *proposals.CommandSwitch
	// historyCfg is the settings file of the usage history.
	historyCfg  *usagehistory.Settings
	usageSource usage.Source
	// helper asks the root helper for what only root can read.
	helper roothelper.Client
	// storageFree is the free-space check before the history database is compacted; nil means the real one.
	storageFree          usagehistory.FreeFunc
	ticker, inviteTicker func(time.Duration) (<-chan time.Time, func())
	newSampler           func() sampler
	hub                  usageHub
	// history and now are set before the first request; history is nil only in tests that never read it.
	history *collector
	now     func() time.Time
	db      admins.Database
	// stationHome and stationOwner say where the key file of the control stations is and who must own it.
	stationHome  string
	stationOwner uint32
	commands     *control.Registry
	actions      map[string]string
	// notify is nil while the channels of the host cannot be used, vault while the credential store cannot.
	notify *hostNotify
	vault  *hostvault.Store
	redeem redeemState
	// recipes are the recipes whose secret settings the vault takes.
	recipes *recipe.Registry

	mu sync.Mutex
	// conns maps every open connection to whether it serves a stream; stationConns counts those of the channel
	// of the control stations among them.
	conns        map[net.Conn]bool
	stationConns int
	streams      int
}

// serve accepts connections on l, the channel of the control stations when station is set, until ctx ends, then
// closes l and every open connection and waits for its handlers. It owns l.
func (s *server) serve(ctx context.Context, l net.Listener, station bool) {
	stop := context.AfterFunc(ctx, func() {
		_ = l.Close()
		s.mu.Lock()
		for c, streaming := range s.conns {
			// A stream answers the stop itself, so its last write must not meet a deadline set here.
			if !streaming {
				_ = c.SetDeadline(time.Unix(1, 0))
			}
		}
		s.mu.Unlock()
	})
	defer stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, err := l.Accept()
		if err != nil {
			var refused *localipc.PeerError
			switch {
			case errors.As(err, &refused):
				s.log.Warn("refused peer", "pid", refused.PID)
				continue
			case ctx.Err() != nil || errors.Is(err, net.ErrClosed):
				return
			}
			s.log.Error("accept failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		if ctx.Err() != nil || !s.track(conn, station) {
			_ = conn.Close()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); s.handle(ctx, conn, station) }()
	}
}

// refused records and answers a peer the channel turned away: one that is neither root nor carries the service
// group. It runs under the channel's own short deadline.
func (s *server) refused(conn net.Conn, _ error) {
	uid, err := localipc.PeerUID(conn)
	if err != nil {
		uid = noUID
	}
	s.record(auditlog.Fields{ClientUID: uid, Action: auditlog.OperationControlRefuse}, time.Now(), control.CodeNoAccess)
	_ = control.WriteFrame(conn, failure(control.ErrNoAccess()), control.MaxResponseBytes)
}

// admitted reports whether uid may use the service now: root, or an administrator of the service group per the
// group database as it is now. Any doubt means no.
func (s *server) admitted(uid uint32) bool {
	if uid == 0 {
		return true
	}
	ok, err := s.db.Admin(uid)
	return err == nil && ok
}

// refuse records the refusal of a peer, answers it with e and ends the answer.
func (s *server) refuse(conn net.Conn, uid uint32, start time.Time, e *control.Error) {
	s.record(auditlog.Fields{ClientUID: uid, Action: auditlog.OperationControlRefuse}, start, e.Code)
	s.respond(conn, failure(e))
	linger(conn)
}

// handle serves one connection of the channel of the control stations when station is set, else of the channel
// of the administrators.
func (s *server) handle(ctx context.Context, conn net.Conn, station bool) {
	defer func() {
		s.untrack(conn, station)
		_ = conn.Close()
	}()
	// The peer is checked before anything is read from it; the answers are fixed, so nothing a peer sent is echoed.
	// The control station account is told by its user ID alone, on either channel, and never counts as an
	// administrator; its channel serves nobody else.
	uid, err := s.peer(conn)
	switch {
	case err != nil:
		s.refuse(conn, noUID, time.Now(), control.ErrNoAccess())
		return
	case s.isStation(uid):
		s.serveStation(ctx, conn, uid)
		return
	case station:
		s.refuse(conn, uid, time.Now(), control.ErrNoAccess())
		return
	case !s.admitted(uid):
		s.refuse(conn, uid, time.Now(), control.ErrNotAdmin())
		return
	}
	br := bufio.NewReaderSize(conn, 4096)
	for first := true; ; first = false {
		wait := control.IdleTimeout
		if first {
			wait = control.ReadTimeout
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		raw, err := control.ReadFrame(br, control.MaxRequestBytes)
		start := time.Now()
		if err != nil {
			s.readFailed(ctx, conn, uid, start, err)
			return
		}
		// The administrator right is read again for every request: a revocation applies to an open connection too.
		if !s.admitted(uid) {
			clear(raw)
			s.refuse(conn, uid, start, control.ErrNotAdmin())
			return
		}
		fields, code, resp, keep, stream := s.dispatch(uid, raw)
		clear(raw) // a request may carry a secret
		s.record(fields, start, code)
		if stream != nil {
			s.streamUsage(ctx, conn, br, uid, stream, resp)
			return
		}
		if !s.respond(conn, resp) {
			return
		}
		if !keep {
			linger(conn)
			return
		}
	}
}

// readFailed answers a request that could not be read, unless the peer or the service just ended the
// connection.
func (s *server) readFailed(ctx context.Context, conn net.Conn, uid uint32, start time.Time, err error) {
	var e *control.Error
	if errors.Is(err, control.ErrTooLarge) {
		e = control.NewError(control.CodeTooLarge, "request is too large")
	} else if !errors.Is(err, io.EOF) && ctx.Err() == nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		e = control.NewError(control.CodeBadRequest, "request is incomplete")
	}
	if e != nil {
		s.record(auditlog.Fields{ClientUID: uid, Action: auditlog.OperationControlRequest}, start, e.Code)
		s.respond(conn, failure(e))
		linger(conn)
	}
}

// dispatch answers one request of the user uid and returns the fields of its log entry, which name the command
// and never an argument, and its error code, empty for success. keep is false when the stream cannot be trusted
// any longer. stream is set when the request started a usage stream, which the caller then serves.
func (s *server) dispatch(uid uint32, raw []byte) (fields auditlog.Fields, code string, resp control.Response, keep bool, stream *usageStream) {
	fields = auditlog.Fields{ClientUID: uid, Action: auditlog.OperationControlRequest}
	fail := func(e *control.Error, keep bool) (auditlog.Fields, string, control.Response, bool, *usageStream) {
		return fields, e.Code, failure(e), keep, nil
	}
	var req control.Request
	if err := json.Unmarshal(raw, &req); err != nil || req.Command == "" {
		return fail(control.NewError(control.CodeBadRequest, "request is not a valid command"), false)
	}
	fields.Caller = auditlog.Caller{SudoUID: req.SudoUID, Terminal: req.Terminal, Agent: req.Agent}
	if req.V != control.Version {
		return fail(control.NewError(control.CodeVersion,
			fmt.Sprintf("protocol version %d is not supported; this service speaks version %d", req.V, control.Version)), false)
	}
	cmd, ok := s.commands.Lookup(req.Command)
	if !ok {
		return fail(control.NewError(control.CodeUnknownCommand, "unknown command"), true)
	}
	// The peer was admitted for this request already, so only the class of the command is left to decide.
	if err := admins.Authorize(uid, true, cmd.AccessFor(req.Args)); err != nil {
		var ce *control.Error
		if !errors.As(err, &ce) {
			ce = control.ErrNoAccess()
		}
		fields.Action = auditlog.OperationControlRefuse
		return fail(ce, true)
	}
	fields.Action = s.actions[req.Command]
	c := &call{uid: uid, args: req.Args}
	resp = s.run(cmd, c)
	fields.Station = c.station
	if resp.Error != nil {
		return fields, resp.Error.Code, resp, true, c.stream
	}
	if c.change != nil {
		// The entry of a change names the human behind sudo as its client, not root who reported it.
		fields.ClientUID, fields.Host, code = c.changeUID, c.change, c.changeCode
	}
	if c.local != "" {
		fields.LocalAction, code = c.local, c.changeCode
		// Like a change, a local function is the work of the human behind sudo, when the client names one.
		if req.SudoUID != 0 {
			fields.ClientUID = req.SudoUID
		}
	}
	return fields, code, resp, true, c.stream
}

func (s *server) run(cmd control.Command, c *call) (resp control.Response) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("command panicked", "panic", fmt.Sprint(r))
			resp = failure(control.NewError(control.CodeInternal, "internal error"))
		}
	}()
	value, err := cmd.Handle(withCall(control.WithPeer(context.Background(), c.uid), c), c.args)
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return failure(ce)
		}
		s.log.Error("command failed", "error", err)
		return failure(control.NewError(control.CodeInternal, "internal error"))
	}
	result, err := json.Marshal(value)
	if err != nil {
		s.log.Error("command result cannot be encoded", "error", err)
		return failure(control.NewError(control.CodeInternal, "internal error"))
	}
	return control.Response{V: control.Version, OK: true, Result: result}
}

// record appends the one entry a request leaves; code is empty for success. A failed write is reported and
// changes nothing else.
func (s *server) record(f auditlog.Fields, start time.Time, code string) {
	f.Result, f.Duration = auditlog.ResultSuccess, time.Since(start)
	if code != "" {
		f.Result, f.ErrorCode = auditlog.ResultFailure, code
	}
	if err := s.audit.Append(f); err != nil {
		s.log.Warn("cannot write the action log", "error", err.Error())
	}
}

func failure(e *control.Error) control.Response {
	return control.Response{V: control.Version, Error: e}
}

func (s *server) respond(conn net.Conn, resp control.Response) bool {
	_ = conn.SetWriteDeadline(time.Now().Add(control.WriteTimeout))
	return control.WriteFrame(conn, resp, control.MaxResponseBytes) == nil
}

// lingerWait bounds how long a refused or broken peer may keep sending after its answer.
const lingerWait = time.Second

// linger ends the answer and discards what the peer still sends for a moment, so closing does not reset the
// connection before the peer has read the answer.
func linger(conn net.Conn) {
	if cw, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	_ = conn.SetReadDeadline(time.Now().Add(lingerWait))
	_, _ = io.Copy(io.Discard, io.LimitReader(conn, control.MaxRequestBytes))
}
