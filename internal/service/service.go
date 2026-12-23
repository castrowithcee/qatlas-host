// Package service holds the long-running loop of the qhost service and the channel the command line talks to
// it over.
package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	registryclient "github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// DefaultStateDir is the state directory of the deploy service under systemd's StateDirectory convention.
const DefaultStateDir = "/var/lib/qhost-deploy"

// Config is what Run needs from its caller.
type Config struct {
	// Version is reported by the status command.
	Version string
	// Endpoint is the channel to listen on; control.DeployEndpoint() in production.
	Endpoint localipc.ServiceEndpoint
	// StationEndpoints are the channels for the control stations by role, opened where their directory exists.
	StationEndpoints map[string]localipc.ServiceEndpoint
	// stationHomes are the homes of the control station accounts by role and stationOwner the owner of their key
	// files; tests set them. Nothing means the real homes and root.
	stationHomes map[string]string
	// stationGate, when set, changes the check of the orders of the control stations. Tests only.
	stationGate  func(*stationgate.Gate)
	stationOwner uint32
	// StateDir holds the credential store; it is required. DefaultStateDir in production.
	StateDir string
	// PeerCheck admits the peers of the channel and tells their user. Nil means the user the kernel reports; tests
	// inject their own. Whatever it admits, every request is still checked against the group database.
	PeerCheck PeerCheck
	// GroupFile and PasswdFile are the group database of that check; empty means /etc/group and /etc/passwd.
	// Tests point them at files of their own.
	GroupFile, PasswdFile string
	// Git is the git layer of the repository commands. Nil means the system git through internal/gitrepo;
	// tests inject their own.
	Git Git
	// Executable is the program the credential helper link points at; empty means the running program. Tests
	// inject their own.
	Executable string
	// Deployer brings a stack to a commit. Nil means the engine only polls, updates the working copy and
	// reports pending stacks; it never deploys.
	Deployer engine.Deployer
	// Backups saves and restores the data of a stack. Nil means the backup commands answer that backups are
	// not available.
	Backups Backups
	// Sizes measures the stacks and keeps their last measurement. Nil means the size commands answer that sizes
	// are not available.
	Sizes *stacksize.Service
	// Registry configures the registry clients of the update detection; tests point it at a local server. Its
	// Credential is ignored: logins come from registryCredential.
	Registry registryclient.Options
	// Changelog configures the GitHub client of the changelogs; tests point it at a local server. Its Token and
	// CacheDir are ignored: the token comes from the credential "github.com" and the cache lives in StateDir.
	Changelog changelog.Options
	// Engine names the container engine the service serves, as in control.SourceConflict.Engine: "system" or
	// "rootless:<user>". Empty means control.EngineSystem. Containers are reported with it.
	Engine string
	// DockerSocket is the socket of the container engine; empty means DefaultDockerSocket. It is read only
	// when Docker is nil.
	DockerSocket string
	// Docker reads the containers of the host. Nil means the container engine at DockerSocket; tests inject
	// their own.
	Docker Docker
	// ContainerWait bounds how long a container start or restart waits for the container to be ready; zero means
	// one minute. Tests shorten it.
	ContainerWait time.Duration
	// DumpExec runs the dump of a database in its container. Nil means the dump command answers that dumps are not
	// available; tests inject their own.
	DumpExec dbdump.Exec
	// DumpLoad loads a dump into its container during the restore of a stack. Nil means the restore of a stack is not
	// available; tests inject their own.
	DumpLoad dbdump.Load
	// PollInterval is the time between repository polls; zero means engine.DefaultInterval.
	PollInterval time.Duration
	// RunGap is the wait between two runs of the service, whose runs all go through one engine.Queue; zero waits
	// for nothing. The deploy service sets engine.HostGap.
	RunGap engine.Gap
	// Clock drives the poll loop, the maintenance window, the regular registry check and the notification
	// digests; nil means the system clock. Tests inject their own.
	Clock engine.Clock
	// Notify configures the notification sender; tests give it the roots of a local server and short waits. Its
	// Redactor is ignored: the service's own redactor is used.
	Notify notify.Options
	// EventDir is the drop folder this instance hands its events to the host service through while it follows the
	// channels of the host. Empty means it cannot follow.
	EventDir string
	// HookDir is the folder the webhook receiver leaves its markers for this instance in, one file per stack to
	// check at once. Empty means no markers are taken. A folder that does not exist is no error.
	HookDir string
	// HostBackupOff tells whether the host switched automatic backups off for all stacks; stack check reports it.
	// Nil means it did not. The deployer is given the same function.
	HostBackupOff func() bool
	// WindowHostFile is the file of the host window every instance follows unless it has an own window; empty
	// means window.HostFilePath. Tests point it into a temporary folder.
	WindowHostFile string
	// DisplayNameFile is the file of the display name of the host that the notifications show; empty means
	// displayname.FilePath. Tests point it into a temporary folder.
	DisplayNameFile string
	// WindowHostPoll is how often the service looks whether that file changed; zero means ten seconds. Tests shorten it.
	WindowHostPoll time.Duration
	// HeavyLine is the abstract socket name of the host's line of heavy tasks the maintenance window takes its turn
	// in; empty takes no turn. The deploy service sets heavy.DefaultName; tests give a name of their own.
	HeavyLine string
	// HookInterval is the time between looks into HookDir; zero means two seconds. Tests shorten it.
	HookInterval time.Duration
	// MonitorInterval is the time between container readings of the failure monitor; zero means 30 seconds.
	MonitorInterval time.Duration
	// RepairDelays are the waits before the three repair attempts and UnhealthyAfter is how long a container
	// must be unhealthy to count as failed; zero means the product values. Tests shorten them.
	RepairDelays   [engine.MaxRepairAttempts]time.Duration
	UnhealthyAfter time.Duration
	// OnMonitorEvent, when set, is told every failed and recovered transition of an own stack's containers and
	// every halted repair. It runs in the monitor's goroutine and must return quickly.
	OnMonitorEvent func(MonitorEvent)
	// OnUpdateAvailable, when set, is told every stack in manual mode the maintenance window or the regular
	// registry check found an update for. It runs in their goroutine and must return quickly.
	OnUpdateAvailable func(UpdateNotice)

	// registryHook, when set, sees the registry once every command is registered. Tests only.
	registryHook func(*control.Registry)
	// pollHook, when set, sees the regular registry check before it starts. Tests only.
	pollHook func(*pollService)
	// firstHook, when set, sees the check after a stack's first run before any run. Tests only.
	firstHook func(*firstCheck)
}

// Run serves the channel until ctx ends and then returns nil: a stop request is the normal way for the service
// to end. It fails if the channel cannot be opened.
func Run(ctx context.Context, log *slog.Logger, cfg Config) (err error) {
	secrets := &redact.Redactor{}
	// credSecrets holds the secrets of no stack, the notification and registry credentials. The texts of a run
	// event are already redacted with the secrets of their own stack.
	credSecrets := &redact.Redactor{}
	book := &secretBook{all: secrets, host: credSecrets}
	next := log.Handler()
	var logs *logStore
	if cfg.StateDir != "" {
		// The store sits behind the masking, so only masked lines reach the files.
		logs = newLogStore(filepath.Join(cfg.StateDir, logDirName))
		next = teeHandler{primary: next, store: logs.handler()}
	} else {
		logs = newLogStore("")
	}
	log = slog.New(redactHandler{next: next, r: secrets})
	// The service does not start on a file it must not read, and says which file in its log.
	defer func() {
		var fe *formatnum.Error
		if errors.As(err, &fe) {
			log.Error("the service does not start: a state file has an unsupported format number", "file", fe.File, "error", fe.Error())
		}
	}()
	// The channel's lock must keep a second instance away before opening the store sweeps the temporary
	// files of a write the first instance may be doing.
	l, err := cfg.Endpoint.Listen()
	if err != nil {
		return fmt.Errorf("open the service channel: %w", err)
	}
	defer func() { _ = l.Close() }()
	store, err := credentials.Open(cfg.StateDir, func(v ...string) { secrets.Add(v...); credSecrets.Add(v...) })
	if err != nil {
		return fmt.Errorf("open the credential store: %w", err)
	}
	if cfg.Deployer != nil {
		exe := cfg.Executable
		if exe == "" {
			if exe, err = resolvedExecutable(); err != nil {
				return fmt.Errorf("find the running program: %w", err)
			}
		}
		if err := prepareDockerConfig(cfg.StateDir, exe, log); err != nil {
			return fmt.Errorf("prepare the docker configuration: %w", err)
		}
	}
	registry := control.NewRegistry()
	if err := registerServiceLogCommands(registry, logs, secrets); err != nil {
		return err
	}
	// Only the service writes the action log. A service without a state directory keeps none.
	var audit auditSink
	if cfg.StateDir != "" {
		auditDir := filepath.Join(cfg.StateDir, deploylog.DirName)
		logger, err := deploylog.Open(auditDir)
		if err != nil {
			return err
		}
		audit = logger
		if err := registerAuditCommands(registry, auditDir); err != nil {
			return err
		}
		if err := registerStateCheck(registry, cfg.StateDir); err != nil {
			return err
		}
	}
	started := time.Now().UTC().Truncate(time.Second)
	notifier, err := newNotifyService(cfg.StateDir, cfg.EventDir, cmp.Or(cfg.DisplayNameFile, displayname.FilePath), store, cfg.Notify, credSecrets, cfg.Version, cfg.Clock, log)
	if err != nil {
		return fmt.Errorf("prepare the notifications: %w", err)
	}
	// Deferred first, so it runs after the engine has stopped and queued its last events.
	defer notifier.close()
	if err := registerNotifyCommands(registry, notifier); err != nil {
		return err
	}
	deployer := cfg.Deployer
	if deployer != nil {
		deployer = redactingDeployer{next: deployer, r: book}
	}
	first := newFirstCheck(log)
	if cfg.firstHook != nil {
		cfg.firstHook(first)
	}
	eng, err := openSources(cfg.StateDir, store, cfg.Git, engine.Config{
		Deployer: deployer, Events: first.after(notifier.runEvent), Redact: secrets.Apply, RedactStack: book.apply, Interval: cfg.PollInterval, Clock: cfg.Clock, Queue: engine.NewQueue(cfg.RunGap, cfg.Clock, log),
	}, log)
	if err != nil {
		return fmt.Errorf("prepare the stack folders: %w", err)
	}
	notifier.bindRunLog(eng.AppendLog)
	if err := registerCredentialCommands(registry, store, eng); err != nil {
		return err
	}
	repo := newRepoService(cfg.StateDir, store, eng, cfg.HostBackupOff)
	repo.rootless = rootlessEngine(cfg.Engine)
	repo.joins = appnet.Open(cfg.StateDir)
	repo.netProbe, _ = cfg.Deployer.(networkProber)
	repo.snapshot = eng.Snapshot
	if err := registerRepoCommands(registry, repo); err != nil {
		return err
	}
	upd, err := registerUpdateCommands(registry, repo, eng, store, cfg.Registry, cfg.Changelog)
	if err != nil {
		return err
	}
	upd.detector.Logger = log
	defer first.bind(ctx, upd, cfg.Clock)()
	win, err := newWindowService(cfg.StateDir, cmp.Or(cfg.WindowHostFile, window.HostFilePath), cfg.WindowHostPoll, cfg.HeavyLine, upd, cfg.Clock, log, func(n UpdateNotice) {
		if cfg.OnUpdateAvailable != nil {
			cfg.OnUpdateAvailable(n)
		}
		notifier.updateAvailable(n)
	})
	if err != nil {
		return fmt.Errorf("prepare the maintenance window: %w", err)
	}
	win.checkFailed, win.patches = notifier.checkFailed, notifier.patchAvailable
	poll := newPollService(win, cfg.Clock)
	first.poll = poll
	if err := registerWindowCommands(registry, win); err != nil {
		return err
	}
	if err := registerRunCommands(registry, eng, cfg.Version, started, win.status, cfg.HostBackupOff); err != nil {
		return err
	}
	if err := errors.Join(registerCancelCommand(registry, eng), registerChangeCommands(registry, eng),
		registerNetworkCommands(registry, eng, cfg.StateDir, networkRemoverOf(cfg.Deployer), log)); err != nil {
		return err
	}
	if err := errors.Join(registerBackupSizeCommands(registry, eng, cfg, secrets.Apply, book.register, log),
		registerStackActionCommands(registry, eng, book.apply, log)); err != nil {
		return err
	}
	db := groupDB{group: cmp.Or(cfg.GroupFile, defaultGroupFile), passwd: cmp.Or(cfg.PasswdFile, defaultPasswdFile)}
	proposalNow, grantNow := clockNows(cfg.Clock)
	grantStore, err := grants.Open(cfg.StateDir)
	if err != nil {
		return fmt.Errorf("prepare the grants: %w", err)
	}
	grantSvc := &grantService{
		store: grantStore, users: db.database(), now: grantNow,
		stackKnown: eng.hasStack, stackSetup: eng.stackSetupWith(cfg.HostBackupOff), log: log,
	}
	hooks := &proposalHooks{log: log, stackKnown: eng.hasStack, channelKnown: notifier.hasChannel, grants: grantSvc,
		currentSettings: eng.currentSettings, stackStatus: eng.stackStatus, updateBase: eng.updateBase, rollbackCheck: eng.rollbackCheck, bindChanges: eng.sourceBindings(), ownWindow: win.ownWindow, credentialKnown: credentialKnown(store), submitted: notifier.submit}
	props := proposalStore(cfg.StateDir, db.passwd, proposalNow, hooks)
	if err := props.Register(registry); err != nil {
		return err
	}
	if err := registerSettingsCommands(registry, eng, cfg.HostBackupOff, rootlessEngine(cfg.Engine), secrets.Apply, log); err != nil {
		return err
	}
	moves := newMoveCheck(eng, store, grantStore, cfg.Engine, cfg.Sizes, log)
	stations := newStationService(cfg, db, eng, props, grantSvc, moves, log)
	if err := errors.Join(registerGrantCommands(registry, grantSvc), registerMoveCheckCommand(registry, moves), stations.register(registry, cfg.StateDir)); err != nil {
		return err
	}
	metrics, closeRuntime, err := registerStorage(registry, cfg, eng, logs, grantNow, log)
	if err != nil {
		return err
	}
	defer closeRuntime()
	repo.limits = metrics.limits
	repo.stopped = func(name string) *control.HoldInfo {
		if st, ok, err := eng.Stack(name); err == nil && ok && st.Stopped != nil {
			return &control.HoldInfo{Since: st.Stopped.Since}
		}
		return nil
	}
	if err := registerSecretCommands(registry, eng, secrets, book, log); err != nil {
		return err
	}
	dock, closeDock, err := engineOf(cfg)
	if err != nil {
		return err
	}
	defer closeDock()
	repo.docker = dock
	containers, err := registerContainerCommands(registry, repo, eng, book, dock, cfg, moves, log)
	if err != nil {
		return err
	}
	grantSvc.containerStack, upd.grants, upd.changelog.waits.now, containers.history, stations.stacks.containers, stations.orders.own, stations.preview.history = containers.ownStack, grantSvc, grantNow, metrics.history, containers.stackContainers, containers.ownContainers, metrics.store
	eng.history.Store(metrics.history)
	projects, _ := cfg.Deployer.(projectRunner)
	if err := errors.Join(registerInspectCommands(registry, repo, dock, projects, log, hooks), registerRemoveCommands(registry, eng, cfg, containers, grantStore, metrics.store)); err != nil {
		return err
	}
	bundler := newFailureBundler(metrics.history, notifier.monitorEvent, notifier.recurring, log)
	mon := newContainerMonitor(monitorConfig{
		Docker: dock, Engine: eng, Clock: cfg.Clock, Interval: cfg.MonitorInterval, RepairDelays: cfg.RepairDelays, UnhealthyAfter: cfg.UnhealthyAfter, Log: log, Changed: eng.changes.Bump,
		StackDirs: func() map[string]string { return repo.stackDirs(log, nil) }, HTTPChecks: eng.httpChecks, Rootless: rootlessEngine(cfg.Engine), Diagnose: failureDiagnosis(cfg.Deployer, eng, book), History: metrics.history, Bundler: bundler,
		Hook: func(ev MonitorEvent) {
			logMonitorEvent(log, ev)
			bundler.event(ev)
			if cfg.OnMonitorEvent != nil {
				cfg.OnMonitorEvent(ev)
			}
		},
	})
	engineDone := make(chan struct{})
	go func() {
		defer close(engineDone)
		eng.run(ctx)
	}()
	defer func() { <-engineDone }()
	sampler := metrics.sampler(dock, cfg.Clock, func() map[string]string { return repo.stackDirs(log, nil) }, notifier.limitNear, log)
	defer backgrounds(ctx, mon.run, cfg.Sizes.Run, win.sched.Run, sampler.run)()
	if cfg.pollHook != nil {
		cfg.pollHook(poll)
	}
	defer background(ctx, poll.run)()
	if cfg.HookDir != "" {
		marks := newMarkerService(cfg.HookDir, cfg.Clock, cfg.HookInterval, poll.CheckStack, log)
		defer background(ctx, marks.run)()
	}
	if cfg.registryHook != nil {
		cfg.registryHook(registry)
	}
	stations.audit = audit
	defer background(ctx, stations.run)()
	log.Info("service started")
	serve(ctx, l, registry, peerCheck(cfg), db.authorize, grantSvc.cover, eng.runHolds, log, audit)
	log.Info("service stopped")
	return nil
}

// clockNows returns the clock's reading of now, nil for the system clock, and the same with the system clock
// filled in.
func clockNows(c window.Clock) (proposal, grant func() time.Time) {
	if c == nil {
		return nil, time.Now
	}
	return c.Now, c.Now
}
