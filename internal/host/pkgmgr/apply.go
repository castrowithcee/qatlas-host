package pkgmgr

import (
	"fmt"
	"regexp"
	"time"
)

// Operation is a change of the packages of the host that root runs.
type Operation string

const (
	// OpRefresh downloads the current package list. Nothing is installed.
	OpRefresh Operation = "refresh"
	// OpUpgradeAll installs every update that the package manager can install on its own.
	OpUpgradeAll Operation = "upgrade"
	// OpUpgradeSecurity installs the updates of the named packages only, and never installs a new package.
	OpUpgradeSecurity Operation = "upgrade-security"
	// OpInstall installs the named packages that are not installed yet. A package that is installed already
	// is never upgraded by it.
	OpInstall Operation = "install"
	// OpRestore installs like OpInstall and removes nothing: it fails instead of replacing a package that is here.
	OpRestore Operation = "restore"
	// OpRemove removes the named packages; see RemoveKeepsAllConfig for their configuration files.
	OpRemove Operation = "remove"
)

// needsPackages reports whether op acts on named packages.
func (op Operation) needsPackages() bool {
	return op == OpUpgradeSecurity || op == OpInstall || op == OpRestore || op == OpRemove
}

// LockWait is how long a command waits for another package manager run to finish before it gives up.
const LockWait = 10 * time.Minute

// LockWaitFor is how long the commands of the named backend wait for another run of the package manager; 0 means
// without a bound (dnf).
func LockWaitFor(backend string) time.Duration {
	if backend == (dnf{}).Name() {
		return 0
	}
	return LockWait
}

// RemoveKeepsAllConfig reports whether a removal keeps every configuration file of the package (apt). rpm keeps
// only the files that were changed, as .rpmsave files.
func RemoveKeepsAllConfig(backend string) bool { return backend != (dnf{}).Name() }

// MaxPackages bounds the packages of one OpUpgradeSecurity run.
const MaxPackages = 500

// ValidPackage reports whether name can be a package name of any backend, for checks that run without a host.
// A name never starts with a dash, and has no space or control character. Commands and Installed check the
// stricter form of the backend of the host.
func ValidPackage(name string) error { return validName(rpmPackageName, name) }

func validName(re *regexp.Regexp, name string) error {
	if len(name) > 100 || !re.MatchString(name) {
		return fmt.Errorf("%q is not a package name", name)
	}
	return nil
}

// Commands returns the command lines of an operation for the backend of the host, each with its Argv as it runs.
// They are non-interactive and wait for the lock of the package manager. Env is read only to detect the backend.
func Commands(env Env, op Operation, packages []string) (backend string, argv [][]string, err error) {
	be := Detect(env)
	if be == nil {
		return "", nil, ErrUnsupported
	}
	if op.needsPackages() {
		if len(packages) == 0 || len(packages) > MaxPackages {
			return "", nil, fmt.Errorf("name between 1 and %d packages", MaxPackages)
		}
		for _, p := range packages {
			if err := validName(be.PackageName(), p); err != nil {
				return "", nil, err
			}
		}
	} else if len(packages) > 0 {
		return "", nil, fmt.Errorf("%s takes no packages", op)
	}
	argv, err = be.Commands(op, packages)
	return be.Name(), argv, err
}

// ErrUnsupported is the answer for a host whose package manager has no backend.
var ErrUnsupported = fmt.Errorf("this host has no supported package manager: only apt (Debian, Ubuntu) and dnf (RHEL, Rocky Linux, AlmaLinux) can install updates so far")

// Commands of apt run through env so that debconf and needrestart never ask, and with the lock wait of apt.
// A configuration file the admin changed is kept and the package default is taken for the rest, so that no
// question about a file is left unanswered.
func (apt) Commands(op Operation, packages []string) ([][]string, error) {
	argv := []string{"env", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a", "apt-get",
		"-o", fmt.Sprintf("DPkg::Lock::Timeout=%d", int(LockWait.Seconds()))}
	install := []string{"-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}
	switch op {
	case OpRefresh:
		argv = append(argv, "update")
	case OpUpgradeAll:
		argv = append(append(argv, install...), "upgrade")
	case OpUpgradeSecurity:
		argv = append(append(append(argv, install...), "install", "--only-upgrade"), packages...)
	case OpInstall:
		// "--" ends the options, so that no name can act as one.
		argv = append(append(append(argv, install...), "install", "--no-upgrade", "--"), packages...)
	case OpRestore:
		argv = append(append(append(argv, install...), "install", "--no-upgrade", "--no-remove", "--"), packages...)
	case OpRemove:
		argv = append(append(append(argv, install...), "remove", "--"), packages...)
	default:
		return nil, fmt.Errorf("unknown operation %q", op)
	}
	return [][]string{argv}, nil
}
