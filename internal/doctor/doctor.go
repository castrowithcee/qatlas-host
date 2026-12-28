// Package doctor holds the checks of 'qhost doctor': the host service, the deploy service, the transitions of a
// release, the stored state and the installed program. It builds a registry for the doctor package of the kit; every check reads files and asks
// systemd and works below a root directory, so tests run on a copy of the tree with a faked systemd. Only the
// checks listed in repairable offer a repair (repair.go); 'qhost doctor' runs it after a yes or with
// --confirm.
//
// A further area adds its checks by writing one function beside the ones in New and calling it at its place in the
// order. A check that needs root says so in its doctor.Check, and reads the root through Env, never through the
// file system root.
package doctor

import (
	"context"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"
	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/rootless"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// NoRootReason is the reason of every check that is unchecked for lack of root.
const NoRootReason = "needs root to read this; run 'sudo qhost doctor'"

// Transition is one step of a release for a host that ran an earlier one, as the register of the program holds it.
// Done reports whether the host already has the step; root is Env.Root. StartOnly marks a step that only the start
// step of the deploy service runs, so a restart of that service, not 'update migrate', brings it.
type Transition struct {
	Name      string
	StartOnly bool
	Done      func(ctx context.Context, root string) (bool, error)
}

// Service is a running service whose version is compared with the installed program. Version returns the empty
// string when the service does not run; an error means it could not be asked.
type Service struct {
	Name    string
	Version func(ctx context.Context) (string, error)
}

// Env is everything the checks read from outside. The zero value of each optional field is the real host.
type Env struct {
	// Root is prepended to every host path. Empty in production.
	Root string
	// IsRoot reports whether the process has root. Nil means no.
	IsRoot func() bool
	// Query asks systemd. Nil runs systemctl.
	Query syscheck.Querier
	// LookupUser and LookupGroup resolve a name to an id. Nil uses the system databases.
	LookupUser, LookupGroup func(name string) (uint32, error)
	// UserIDExists and GroupIDExists tell whether an account or group with the number exists. Nil uses the
	// system databases.
	UserIDExists, GroupIDExists func(id uint32) (bool, error)
	// Deploy is the host of the setup of the deploy service, whose detection the checks share with the setup
	// plan; its Root is replaced by Root. The zero value is the real host.
	Deploy deploysetup.Host
	// ProcRoot is the process information tree. Empty means /proc.
	ProcRoot string
	// Transitions is the register of the release.
	Transitions []Transition
	// Services are the running services whose version is compared with the installed program.
	Services []Service
	// InstalledVersion returns the version of the program file at ProgramPath.
	InstalledVersion func(ctx context.Context) (string, error)
	// Redactor masks the texts of the findings. Nil leaves them unchanged.
	Redactor *redact.Redactor
	// Run runs the commands of a repair without a shell. Nil runs the real ones.
	Run syscheck.Runner
	// WaitNoRun returns once the deploy service at ep has no run in progress that a restart would cut off. Nil
	// waits for real, up to runwait.Limit, and tells on standard error what it waits for.
	WaitNoRun func(ctx context.Context, ep localipc.ServiceEndpoint) error
	// ApplyTransition makes the transition of the register with this name, as the update does. Nil means the
	// repair of transitions is not offered.
	ApplyTransition func(ctx context.Context, name string) error
	// SetAside renames the stored file src to dst, journaled so that it can be undone. Nil means a refused file has no
	// repair.
	SetAside func(ctx context.Context, src, dst string) error
	// Dial connects to the unix socket at path and closes it again, to see that an engine answers. Nil connects
	// for real.
	Dial func(ctx context.Context, path string) error
	// Folders is the code of the commands the checks of the stack folders use.
	Folders Folders
	// RootlessScan asks the rootless engines of the host's users. Nil leaves out the check of the engines
	// that have no deploy instance.
	RootlessScan func(ctx context.Context) rootless.Scan
	// Sudo runs 'sudo' with the arguments and returns its output; it is always called with -n. Nil runs the real one.
	Sudo func(ctx context.Context, args ...string) ([]byte, error)
	// CurrentUser is the name of the account that runs the doctor, whose sudo rules are the only ones it can read
	// without root. Nil asks the system.
	CurrentUser func() string
	// Ask calls a read command of the service named by target (TargetHost, TargetDeploy or InstanceTarget) and
	// decodes the result, so an administrator without root checks what only root can read as a file. Nil means a
	// check that needs root is unchecked without it. An error of the service is a *control.Error.
	Ask func(ctx context.Context, target, command string, result any) error
	// Now is the clock of the name of a file set aside. Nil means time.Now.
	Now func() time.Time
	// SELinux reads the mode and labels and runs the repairs of SELinux; its Root is replaced by Root. The zero value
	// is the real host.
	SELinux selinux.Host
}

// New returns the registry of all checks, in the order they run and are shown.
func New(env Env) (*kit.Registry, error) {
	reg := kit.New(kit.Options{Redactor: env.Redactor, IsRoot: env.IsRoot, NoRootReason: NoRootReason})
	for _, add := range []func(*kit.Registry, Env) error{
		registerHostService,
		registerHelper,
		registerProgramCheck, registerFileCheck,
		registerStationRunner, registerBreakInReaction,
		registerHostJournal,
		registerHostVault,
		registerDeployService, registerInstances, registerHook, registerEvents, registerStationChannels, registerEngines, registerFolders, registerOwners, registerSELinux, registerAgentRisk, registerTransitions, registerDeployState, registerDeployLimits, registerDeployCredentials, registerBinary,
	} {
		if err := add(reg, env); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

// readOnly drops the repairs of a check that does not offer one.
func readOnly(c kit.Check) kit.Check {
	run := c.Run
	c.Run = func(ctx context.Context) ([]kit.Finding, error) {
		fs, err := run(ctx)
		for i := range fs {
			fs[i].Repair = nil
		}
		return fs, err
	}
	return c
}

// register adds the checks in order; a check that is not repairable loses its repairs.
func register(reg *kit.Registry, checks ...kit.Check) error {
	for _, c := range checks {
		if !isRepairable(c.ID) {
			c = readOnly(c)
		}
		if err := reg.Register(c); err != nil {
			return err
		}
	}
	return nil
}
