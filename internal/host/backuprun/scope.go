package backuprun

import (
	"slices"
	"strings"
)

// DefaultInclude is what every regular backup saves: enough to build the host again on a fresh server, whose
// system comes from its installation. The state of qhost is its own state, that of every deploy service (with *,
// so a rootless instance added later is saved too) and the journal of the changes of the host; its configuration
// lies in /etc. The key files of the accounts of the control stations (control.StationAccount, which the host part
// cannot import; a test of the command surface holds them together) hold public keys only. A path that does not exist
// on the host is left out of the run.
var DefaultInclude = []string{
	"/etc", "/home", "/root", "/srv", "/opt", DockerVolumes,
	"/var/lib/qhost", "/var/lib/qhost-deploy*", "/var/lib/qhost-host/journal",
	"/usr/local", "/var/spool/cron",
	"/var/lib/qhost-control/.ssh/authorized_keys", "/var/lib/qhost-control-propose/.ssh/authorized_keys",
}

// DockerVolumes holds the volumes of the system engine.
const DockerVolumes = "/var/lib/docker/volumes"

// metricsDB is the history database of the host service, written while the backup runs. The backup leaves the
// live file out and saves a copy that the service unit makes first (see the scripts). It is hostservice.MetricsFile
// in the state folder of the host service.
const metricsDB = "/var/lib/qhost/metrics.db"

// deployState matches the state folder of every deploy instance, the system one and each rootless one, and runtimeFile
// is the name of the runtime database in it (runtimedb.File, which the host part cannot import; a test holds them
// together). It is written while the backup runs, so it is handled like metricsDB.
const (
	deployState = "/var/lib/qhost-deploy*"
	runtimeFile = "runtime.db"
)

// machineKey is the machine key of the vault (hostvault.MachineKeyPath, which the host part cannot import; a test of
// the command surface holds them together).
const machineKey = "/var/lib/qhost-host/vault/machine-key"

// contentKey matches the key of the content marks of the journal and the file it is made in (hostchange, a test there
// holds them together).
const contentKey = "/var/lib/qhost-host/*content-key*"

// FixedExclude is left out of every regular backup, whatever a person adds: the machine key of the vault, which
// must not leave the host next to the vault it opens, the key of the content marks, which must not lie beside the journal,
// the backups of the stacks before an update, which stay local,
// the live history database and the live runtime databases, of which a consistent copy is saved, the files of qhost
// in /usr/local, which its installation brings back, and the caches of the users. Folders marked with a CACHEDIR.TAG
// are left out as well (--exclude-caches).
var FixedExclude = []string{
	machineKey, contentKey,
	"/var/lib/qhost-deploy*/backups",
	metricsDB, metricsDB + "-wal", metricsDB + "-shm",
	deployState + "/" + runtimeFile, deployState + "/" + runtimeFile + "-wal", deployState + "/" + runtimeFile + "-shm",
	"/usr/local/bin/qhost", "/usr/local/bin/qhost-control-shell",
	"/usr/local/lib/systemd/system/qhost.service", "/usr/local/lib/systemd/system/qhost-*",
	"/usr/local/share/man/man1/qhost.1", "/usr/local/share/man/man1/qhost-*.1", "/usr/local/share/doc/qhost",
	"/home/*/.cache", "/root/.cache",
}

// IncludeAll is everything the backup saves: the default scope and the paths a person added.
func (s Settings) IncludeAll() []string { return append(slices.Clone(DefaultInclude), s.Include...) }

// ExcludeAll is everything the backup leaves out: the fixed exclusions and the patterns a person added.
func (s Settings) ExcludeAll() []string { return append(slices.Clone(FixedExclude), s.Exclude...) }

// packageLists are the commands that print the installed packages, by package manager (pkgmgr): the list goes into
// every backup, so the packages can be installed again on a fresh server. dpkg --set-selections reads the first.
var packageLists = map[string][]string{
	"apt": {"dpkg", "--get-selections"},
	"dnf": {"/bin/sh", "-c", keepDomainScript, "packages", "rpm", "--query", "--all"},
}

// keepDomainScript runs its arguments in the domain of the shell where SELinux runs. The service has NoNewPrivileges, so
// SELinux refuses the move of rpm into its own domain and logs a denial, then runs it in the domain of the caller; runcon
// asks for that domain up front, which needs no permission of the policy.
const keepDomainScript = `if selinuxenabled 2>/dev/null; then exec runcon "$(id -Z)" "$@"; fi; exec "$@"`

// KeepsPackageDomain reports whether the content of a service unit lists rpm packages without a denial of SELinux; a
// unit an earlier release wrote does not.
func KeepsPackageDomain(unit string) bool {
	return !strings.Contains(unit, "rpm --query --all") || strings.Contains(unit, "runcon")
}

// PackageList is the command that lists the installed packages with the package manager of that name, nil when
// there is none for it.
func PackageList(backend string) []string { return slices.Clone(packageLists[backend]) }
