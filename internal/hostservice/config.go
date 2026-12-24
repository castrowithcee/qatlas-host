package hostservice

import (
	"context"
	"net"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/hostkey"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// Config is what Run needs from its caller.
type Config struct {
	// Version is reported by the status command.
	Version string
	// Endpoint is the channel to listen on; control.HostEndpoint() in production.
	Endpoint localipc.ServiceEndpoint
	// StationEndpoints are the channels of the control stations by role, one for each of control.StationAccounts in
	// production; a role without one has no channel.
	StationEndpoints map[string]localipc.ServiceEndpoint
	// StateDir is the state directory; it is created when missing. DefaultStateDir in production.
	StateDir string
	// GroupFile and PasswdFile are the group database of the administrator check; empty means /etc/group and
	// /etc/passwd.
	GroupFile, PasswdFile string
	// DisplayNameFile is the file of the display name of the host; empty means displayname.FilePath. Tests point it
	// into a temporary folder.
	DisplayNameFile string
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

	// FailedServices lists the system services in the failed state; nil turns the watch for failed services and for
	// processes the kernel ended for lack of memory off.
	FailedServices func(context.Context) ([]hostservices.Service, error)
	// SecurityWatch turns the security watch on: logins from unknown origins, failed logins, new administrators, SSH
	// keys and open ports, with its store in the state directory.
	SecurityWatch bool
	// Schedule are the files of the schedule of the host, whose place for the updates of the host sets the time of
	// the security report; zero means the default schedule.
	Schedule schedule.Paths
	// Backup says where the regular backup leaves its files; nil turns the watch and the read of it off.
	Backup *BackupConfig
	// HookSetUp tells whether the webhook receiver is set up, by the unit file the setup writes, which everybody may
	// read; nil means it is not.
	HookSetUp func() bool
	// DeploySetUp says the deploy service of the system engine is set up; nil means it is not.
	DeploySetUp func() bool
	// DeployPresent says any deploy service is set up, also one of a rootless engine; nil means none is.
	DeployPresent func() bool
	// Hooks lists the webhooks the receiver has, as ID, stack and instance without any hash, from its configuration,
	// which everybody may read; nil means it has none.
	Hooks func() ([]control.ProposalHookRemove, error)

	// stationHomes are the homes of the control station accounts by role and stationOwner the owner of their key
	// files; none and 0 mean those of control.StationAccounts and root. Tests set them.
	stationHomes map[string]string
	stationOwner uint32
	// stationPermissions is the file of what the control stations may run, stationRunnerSocket and stationRunnerNetSocket
	// are the sockets of the station runners without and with network, orderPoll the first wait while an order runs; empty means those of the packages and a second. Tests
	// set them.
	stationPermissions, stationRunnerSocket, stationRunnerNetSocket string
	orderPoll                                                       time.Duration
	// areaFile is the file of the purpose areas; empty means areas.FilePath. hostsTicker is the clock of the rounds
	// that ask the coupled hosts; nil means time.NewTicker. Tests set them.
	areaFile    string
	hostsTicker func(time.Duration) (<-chan time.Time, func())
	// moveTimer makes the waits between two steps of the moves of stacks; nil means time.After. Tests set it.
	moveTimer func(time.Duration) <-chan time.Time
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
	// resourceTicker is the clock of the resource watch; nil means time.NewTicker. Tests set it.
	resourceTicker func(time.Duration) (<-chan time.Time, func())
	// oomEvents replaces the read of the kills for lack of memory through the root helper. Tests set it.
	oomEvents func(context.Context, time.Time) (roothelper.OOMEvents, error)
	// updatesRead replaces the read of the pending updates through the package manager. Tests set it.
	updatesRead func(context.Context) (pkgmgr.Overview, error)
	// security replaces the sources of the security watch and turns it on. Tests set it.
	security *securityHooks
	// profileEnv replaces the access of the building blocks of a profile to the host. Tests set it.
	profileEnv *profile.Env
	// helperSocket is the socket of the root helper; empty means roothelper.DefaultSocket. Tests set it.
	helperSocket string
	// vaultWorkFactor lowers the cost of a new passphrase of the vault; 0 is the default of the kit. Tests set it.
	vaultWorkFactor int
	// recipes replaces the recipes of this build. Tests set it.
	recipes *recipe.Registry
	// recipeState and cscliPath are the state file of the recipes and the program cscli, whose presence tells a
	// CrowdSec that qhost does not lead; empty means recipe.StatePath and /usr/bin/cscli. Tests set them.
	recipeState, cscliPath string
	// backupTargets and backupKeys are the list of the backup targets and their keys encrypted for control stations;
	// empty means backuptarget.FilePath and backuptarget.KeptKeysPath. Tests set them.
	backupTargets, backupKeys string
	// profileDir is the folder of the assigned profiles, profileGit and profileProbe reach the Git server of the profile
	// source and profileTicker is the clock of its reads; empty means profile.Dir, internal/gitrepo, hostkey.Probe and
	// time.NewTicker. Tests set them.
	profileDir    string
	profileGit    profileGit
	profileProbe  func(ctx context.Context, host, port string) (hostkey.Key, error)
	profileTicker func(time.Duration) (<-chan time.Time, func())
}

// BackupConfig tells the host service where the regular backup leaves what it reads: the result and the list of the
// snapshots of its last run, which the unit of the backup writes, the service unit whose presence means the backup is
// switched on, and its settings. StaleAfter is how old a result may be, from the weekdays of the backup place of the
// schedule; nil or an error means a week and a day.
type BackupConfig struct {
	ResultPath, SnapshotsPath, ServicePath, SettingsPath string
	// DumpsPath is the summary of the dumps of the databases before a run; empty reads none.
	DumpsPath string
	// CheckResultPath is the result of the last run of the weekly check of the backups; empty means the host service
	// does not watch it.
	CheckResultPath string
	StaleAfter      func() (time.Duration, error)
}
