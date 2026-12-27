// Package uninstall removes both services, the webhook receiver and every instance of the deploy service from the host. It runs as root, deletes only the fixed paths named
// below and the paths deploysetup derives for the instances, and starts programs without a shell; nothing it
// deletes or runs is built from input. The users, their homes and rootless engines, the stack folders, their
// data and the containers are never part of it.
package uninstall

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
)

// The units, users and groups of the two services.
const (
	hostService   = "qhost"
	deployService = "qhost-deploy"
	hookService   = deploysetup.HookService
)

// What the installer and the setup of the deploy service put on the host, and what the services create.
const (
	binaryPath     = "/usr/local/bin/qhost"
	hostUnitPath   = "/usr/local/lib/systemd/system/qhost.service"
	deployUnitPath = "/usr/local/lib/systemd/system/qhost-deploy.service"
	// manDir holds the manpages of the installer: qhost.1 and one qhost-<command>.1 for each command.
	manDir = "/usr/local/share/man/man1"
	// tmpfilesPath is the rule that creates the channel directory of the deploy service at boot.
	tmpfilesPath = "/etc/tmpfiles.d/qhost-deploy.conf"
	// channelDir is that channel directory; the host service's own one belongs to its unit and goes with it.
	channelDir = "/run/qhost-deploy"
	// dropInFile is the drop-in that lists the stack folders the deploy unit may write; dropInDir stays if
	// another drop-in of the administrator is in it.
	dropInFile = "/etc/systemd/system/qhost-deploy.service.d/10-stack-folders.conf"
	dropInDir  = "/etc/systemd/system/qhost-deploy.service.d"
	// vaultDropIn hands the machine key of the vault to the host unit; vaultDropInDir stays if it is not empty.
	vaultDropIn    = "/etc/systemd/system/qhost.service.d/20-vault-machine-key.conf"
	vaultDropInDir = "/etc/systemd/system/qhost.service.d"

	hostStateDir   = "/var/lib/qhost"
	deployStateDir = "/var/lib/qhost-deploy"
	// deployConfigDir is the configuration every deploy service reads, the host window among it.
	deployConfigDir = "/etc/qhost-deploy"
	// journalDir is the root-only folder of the journal of the changes of the host, of the log and backups of the
	// transitions and of the machine key of the vault; it follows the rule of the journal, so it stays unless purged.
	journalDir = "/var/lib/qhost-host"
)

var pagePattern = regexp.MustCompile(`^qhost(-[a-z0-9]+)*\.1$`)

// Host is everything the removal takes from the host. The zero value is the real host; tests set Root and Run
// so that no real path, systemctl or user database is involved.
type Host struct {
	// Root is prepended to every host path; empty in production.
	Root string
	// Run starts a program with an argument list and no shell; nil starts the real one.
	Run func(ctx context.Context, name string, args ...string) error
	// JournalOwner is the user id that owns the journal; 0 in production, tests pass their own user.
	JournalOwner int
}

func (h Host) path(p string) string {
	if h.Root == "" {
		return p
	}
	return filepath.Join(h.Root, filepath.FromSlash(p))
}

func (h Host) run(ctx context.Context, name string, args ...string) error {
	if h.Run != nil {
		return h.Run(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

// Step is one change of the removal. Command is the exact command or the removal it stands for, as shown to
// the person.
type Step struct {
	Command string
	do      func(ctx context.Context) error
}

// Plan is the list of steps the removal needs on this host; it is empty when nothing is left to remove.
type Plan struct {
	Steps []Step
	Purge bool
	// Hook reports that the webhook receiver is on the host: its unit or its configuration is there.
	Hook bool
	// Stations reports that the account of the control stations or something of it is on the host.
	Stations bool
	// Instances are the units of the deploy service instances the removal covers.
	Instances []string
	// Leftover are the units of instances removed earlier whose state or configuration the purge deletes.
	Leftover []string
	// Orders are the journal ids of the changes whose order to take them back after a deadline the removal deletes.
	Orders []string
	// ContainerFirewall reports that the files of ufw hold the block of the firewall for containers, which goes.
	ContainerFirewall bool
	// SELinux reports that the policy module of qhost or the rule of the socket for the proxy is there, which go.
	SELinux bool
	// ContainerTable reports that the table of the firewall for containers under firewalld is set up, which goes.
	ContainerTable bool
	// afterReload are steps that need the units read again first; they follow the daemon-reload.
	afterReload []Step
}

// Empty reports whether nothing is left to do.
func (p Plan) Empty() bool { return len(p.Steps) == 0 }

// Commands returns the exact commands of the steps, in order.
func (p Plan) Commands() []string {
	out := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		out[i] = s.Command
	}
	return out
}

// Sentence says in plain words what the removal does and what stays.
func (p Plan) Sentence() string {
	s := "Remove qhost and the deploy service from this host: both services are stopped and disabled, and the program, " +
		"the units, the drop-ins of the deploy unit and of the vault key, the files of the automatic updates the timer and service of the regular backup where set up and those of the daily comparison of the installed programs and of the daily look for changed system files, the rule of its channel, its drop folder for events, the channels in /run/qhost-stations with their rule and the manpages are deleted."
	deploy := p.removesDeployAccount()
	if deploy && !p.Purge {
		s += " The system user and group qhost-deploy of an earlier setup are deleted too."
	}
	keep := " The state of both services, the configuration of the deploy services with the host window, the journal of the host changes with the machine key of the vault, the empty spool folder /var/spool/qhost-events, the cache and state folders of the regular backup and its check (/var/cache/qhost-backup, /var/lib/qhost-backup, /var/cache/qhost-backup-check and /var/lib/qhost-backup-check), the last result of the comparison of the installed programs in /var/lib/qhost-program-check, the stored state of the system files in /var/lib/qhost-aide, the user qhost and the group qhost stay."
	if p.Purge {
		s += " The state and the log of both services, including credentials, backups and the backup keys kept of coupled hosts, the configuration of the deploy " +
			"services with the host window, the journal of the host changes with the machine key of the vault, the spool folder /var/spool/qhost-events, the cache and state folders of the regular backup and its check (/var/cache/qhost-backup, /var/lib/qhost-backup, /var/cache/qhost-backup-check and /var/lib/qhost-backup-check), the last result of the comparison of the installed programs in /var/lib/qhost-program-check, the stored state of the system files in /var/lib/qhost-aide, the choice of the purpose areas, " + purgedAccounts(deploy) + " are deleted too, and they cannot be restored."
		keep = ""
	}
	if len(p.Instances) > 0 {
		s += " The deploy service instances " + strings.Join(p.Instances, ", ") + " for rootless engines are stopped and " +
			"disabled too, and their drop-in folders, channel rules, channels and drop folders for events and the template unit are deleted."
		if p.Purge {
			s += " Their state and configuration are deleted as well."
		} else {
			s += " Their state and configuration stay."
		}
	}
	if p.Purge && len(p.Leftover) > 0 {
		s += " The state and configuration of the instances " + strings.Join(p.Leftover, ", ") + " removed earlier are deleted too."
	}
	if p.Stations {
		s += " The open sessions of the control stations are ended, and the system users and groups qhost-control and qhost-control-propose of the control stations are deleted, with their homes " +
			"/var/lib/qhost-control and /var/lib/qhost-control-propose that hold the keys, their login entry /usr/local/bin/qhost-control-shell and the rules and directories of their channels " +
			"/run/qhost-control and /run/qhost-control-propose, so control stations lose their access."
	}
	if p.Hook {
		s += " The webhook receiver qhost-hook is stopped and disabled, and its unit, the rule of its marker folders and /run/qhost-hook are deleted."
		if p.Purge {
			s += " Its configuration /etc/qhost-hook with the hooks, the system user and the group qhost-hook are deleted too."
		} else {
			s += " Its configuration, the user and the group qhost-hook stay."
		}
	}
	if len(p.Orders) > 0 {
		s += " The timers that would take back the changes " + strings.Join(p.Orders, ", ") + " of the journal after their deadline are stopped and deleted. These changes stay as they are and are not taken back any more; their journal entries note that the deadline ended."
	}
	return s + p.seLinuxSentence() + p.firewallSentence() + keep + " The backup targets, the settings of the regular backup and the snapshots at the targets stay. " +
		"The stack folders, their data and the containers, and the users, their homes and rootless engines are not touched."
}

// Apply carries out the steps in order and stops at the first failure; what ran stays in place, and a repeated
// removal continues from there.
func (p Plan) Apply(ctx context.Context) error {
	for _, s := range p.Steps {
		if err := s.do(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.Command, err)
		}
	}
	return nil
}

// Targets lists every path the removal can delete on a host that has everything, for pages the manpages of
// the program. With the files of the orders that take a change back after a deadline, which the removal finds by
// name (roothelper.OrderFiles), it is the only list of what is deleted.
// instances are the instances of the host; their paths come from deploysetup.
func Targets(purge bool, pages []string, instances ...deploysetup.Instance) []string {
	out := append(append(append([]string{hostUnitPath, deployUnitPath, dropInFile, dropInDir, vaultDropIn, vaultDropInDir}, autoTargets()...), backupUnits()...), programCheckPaths()...)
	out = append(out, tmpfilesPath, channelDir,
		deploysetup.HookUnitPath(), deploysetup.HeavyTurnUnitPath(), deploysetup.HookTmpfilesConf, deploysetup.HookRunDir)
	out = append(append(append(out, socketRunnerUnits()...), rootSettings...), deploysetup.HelperSocketPath(), deploysetup.HelperTemplatePath(), deploysetup.EventsTmpfilesConf, deploysetup.SystemEventsDir(),
		deploysetup.StationsTmpfilesConf, deploysetup.StationsDir, deploysetup.ProxySocketTmpfilesConf, traefikfilter.Dir,
		control.StationShell)
	for _, a := range control.StationAccounts() {
		out = append(append(out, a.TmpfilesConf()), stationDirs(a)...)
	}
	for _, i := range instances {
		out = append(out, i.DropInDir(), i.TmpfilesConf(), i.ChannelDir(), i.EventsDir())
	}
	if len(instances) > 0 {
		out = append(out, deploysetup.TemplatePath())
	}
	for _, page := range validPages(pages) {
		out = append(out, manDir+"/"+page)
	}
	out = append(append(out, containerTableFiles()...), sudolink.Path, binaryPath)
	if purge {
		out = append(out, hostStateDir, deployStateDir, deployConfigDir, journalDir, deploysetup.HookConfigDir, deploysetup.EventsDir, areas.FilePath, guided.DefaultMarker)
		out = append(out, stateDirs()...)
		for _, i := range instances {
			out = append(out, i.StateDir(), i.ConfigDir())
		}
	}
	return out
}

func validPages(pages []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range pages {
		if pagePattern.MatchString(p) && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// guardKept refuses a removal whose directories, which go with everything in them, would reach a stack folder of
// keep.
func guardKept(instances, purged []deploysetup.Instance, purge bool, keep []string) error {
	recursive := []string{channelDir, deploysetup.HookRunDir, deploysetup.SystemEventsDir(), deploysetup.StationsDir}
	for _, a := range control.StationAccounts() {
		recursive = append(recursive, stationDirs(a)...)
	}
	for _, i := range instances {
		recursive = append(recursive, i.ChannelDir(), i.EventsDir())
	}
	if purge {
		recursive = append(recursive, hostStateDir, deployStateDir, deployConfigDir, journalDir, deploysetup.HookConfigDir,
			deploysetup.EventsDir)
		recursive = append(recursive, stateDirs()...)
		for _, i := range purged {
			recursive = append(recursive, i.StateDir(), i.ConfigDir())
		}
	}
	for _, target := range recursive {
		for _, k := range keep {
			if overlaps(target, k) {
				return fmt.Errorf("%s would delete the stack folder %s or a part of it; nothing was changed", target, k)
			}
		}
	}
	return nil
}

// Plan checks the host and returns the steps still needed. It changes nothing; an error means the removal
// cannot start, with nothing changed. pages are the file names of the manpages of the program. keep are paths
// that must stay, the bound stack folders: a plan whose deletions would reach one, or lie in one, is refused.
func (h Host) Plan(purge bool, pages, keep []string) (Plan, error) {
	instances, err := deploysetup.Instances(h.Root)
	if err != nil {
		return Plan{}, err
	}
	// A removal without --purge deletes the rules the instances are found by, so a later purge finds their state
	// and configuration by name.
	purged := instances
	var leftover []deploysetup.Instance
	if purge {
		if leftover, err = h.leftover(instances); err != nil {
			return Plan{}, err
		}
		purged = append(slices.Clone(instances), leftover...)
	}
	if err := guardKept(instances, purged, purge, keep); err != nil {
		return Plan{}, err
	}
	plan := Plan{Purge: purge, Hook: h.hookPresent(purge)}
	for _, i := range instances {
		plan.Instances = append(plan.Instances, i.Unit())
	}
	for _, i := range leftover {
		plan.Leftover = append(plan.Leftover, i.Unit())
	}
	add := func(command string, do func(ctx context.Context) error) {
		plan.Steps = append(plan.Steps, Step{Command: command, do: do})
	}
	command := func(name string, args ...string) {
		add(name+" "+strings.Join(args, " "), func(ctx context.Context) error { return h.run(ctx, name, args...) })
	}
	exists := func(p string) (bool, error) {
		parent := filepath.Dir(h.path(p))
		if info, err := os.Lstat(parent); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return false, fmt.Errorf("%s is a symbolic link; nothing was changed", filepath.Dir(p))
		}
		info, err := os.Lstat(h.path(p))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case err != nil:
			return false, err
		case info.Mode()&fs.ModeSymlink != 0:
			return false, fmt.Errorf("%s is a symbolic link; nothing was changed", p)
		}
		return true, nil
	}
	file := func(p string) error {
		ok, err := exists(p)
		if err != nil || !ok {
			return err
		}
		if info, err := os.Lstat(h.path(p)); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file; nothing was changed", p)
		}
		add("rm "+p, func(context.Context) error { return h.removeFile(p) })
		return nil
	}

	// The sockets of the root processes stop first, so that no new one starts while the rest goes.
	units := map[string]string{hostService: hostUnitPath, deployService: deployUnitPath, hookService: deploysetup.HookUnitPath(),
		deploysetup.HelperSocket: deploysetup.HelperSocketPath()}
	var reload bool
	// The turn units are started by a service of the system and stopped with it; stop what runs before the file goes.
	if ok, err := exists(deploysetup.HeavyTurnUnitPath()); err != nil {
		return Plan{}, err
	} else if ok {
		command("systemctl", "stop", "qhost-heavy-turn@*.service")
		reload = true
	}
	for _, name := range append(runnerSockets(units), deploysetup.HelperSocket, hookService, deployService, hostService) {
		ok, err := exists(units[name])
		if err != nil {
			return Plan{}, err
		}
		if ok {
			command("systemctl", "disable", "--now", name)
			reload = true
		}
	}
	if err := h.planOrders(&plan, exists, file); err != nil {
		return Plan{}, err
	}
	for _, p := range append(socketRunnerUnits(), hostUnitPath, deployUnitPath, deploysetup.HookUnitPath(), deploysetup.HeavyTurnUnitPath(), deploysetup.HelperSocketPath(), deploysetup.HelperTemplatePath()) {
		if err := file(p); err != nil {
			return Plan{}, err
		}
	}
	for _, part := range []func() error{
		func() error { return h.planDropIns(&plan, &reload, exists, file) },
		func() error { return file(tmpfilesPath) },
		func() error { return h.dir(&plan, channelDir, "rm -r "+channelDir, exists) },
		func() error { return h.planFolders(&plan, instances, exists, file) },
		func() error { return h.planStations(&plan, exists, file) },
		func() error { return h.planFirewall(&plan, exists) },
		func() error { return h.planContainerTable(&plan, &reload, exists, file) },
	} {
		if err := part(); err != nil {
			return Plan{}, err
		}
	}
	if len(instances) > 0 {
		reload = true
	}
	for _, i := range instances {
		// The rule goes last: an instance counts as set up while its rule exists, so a removal that stopped
		// earlier finds the instance again.
		command("systemctl", "disable", "--now", i.Unit())
		if err := h.dir(&plan, i.ChannelDir(), "rm -r "+i.ChannelDir(), exists); err != nil {
			return Plan{}, err
		}
		if err := file(i.StackFoldersDropIn()); err != nil {
			return Plan{}, err
		}
		dropIn := i.DropInDir()
		if ok, err := exists(dropIn); err != nil {
			return Plan{}, err
		} else if ok {
			add("rmdir "+dropIn+" if it is empty", func(context.Context) error { return h.removeEmptyDir(dropIn) })
		}
		if err := file(i.TmpfilesConf()); err != nil {
			return Plan{}, err
		}
	}
	if err := file(deploysetup.TemplatePath()); err != nil {
		return Plan{}, err
	}
	if err := h.planPages(&plan, pages, exists); err != nil {
		return Plan{}, err
	}
	if err := h.planProgram(&plan, file); err != nil {
		return Plan{}, err
	}
	if reload || len(plan.Steps) > 0 {
		command("systemctl", "daemon-reload")
		plan.Steps = append(plan.Steps, plan.afterReload...)
	}

	if purge {
		// The folder /etc/qhost belongs to the host service's unit; only the choice of the areas is removed.
		for _, f := range []string{areas.FilePath, guided.DefaultMarker} {
			if err := file(f); err != nil {
				return Plan{}, err
			}
		}
		for _, d := range append([]string{hostStateDir, deployStateDir, deployConfigDir, journalDir, deploysetup.HookConfigDir, deploysetup.EventsDir}, stateDirs()...) {
			if err := h.dir(&plan, d, "rm -r "+d, exists); err != nil {
				return Plan{}, err
			}
		}
		for _, i := range purged {
			for _, d := range []string{i.StateDir(), i.ConfigDir()} {
				if err := h.dir(&plan, d, "rm -r "+d, exists); err != nil {
					return Plan{}, err
				}
			}
		}
	}
	if err := h.planAccounts(&plan, purge); err != nil {
		return Plan{}, err
	}
	plan.Stations = slices.ContainsFunc(plan.Steps, func(s Step) bool { return strings.Contains(s.Command, control.StationUser) })
	return plan, nil
}

// dir adds the removal of the directory p if it exists as a plain directory.
func (h Host) dir(plan *Plan, p, command string, exists func(string) (bool, error)) error {
	ok, err := exists(p)
	if err != nil || !ok {
		return err
	}
	if info, err := os.Lstat(h.path(p)); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a directory; nothing was changed", p)
	}
	plan.Steps = append(plan.Steps, Step{Command: command, do: func(context.Context) error { return h.removeDir(p) }})
	return nil
}

// removeFile deletes the regular file at the host path p; a symbolic link or anything else stays.
func (h Host) removeFile(p string) error {
	info, err := os.Lstat(h.path(p))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file", p)
	}
	return os.Remove(h.path(p))
}

// removeDir deletes the directory at the host path p with everything in it; a symbolic link stays.
func (h Host) removeDir(p string) error {
	info, err := os.Lstat(h.path(p))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s is not a directory", p)
	}
	return os.RemoveAll(h.path(p))
}

// removeEmptyDir deletes the directory at the host path p only when nothing is in it.
func (h Host) removeEmptyDir(p string) error {
	err := os.Remove(h.path(p))
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTEMPTY) {
		return nil
	}
	return err
}

// names returns the first fields of a colon-separated account file below the root.
func (h Host) names(p string) (map[string]bool, error) {
	f, err := os.Open(h.path(p))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := sc.Text(); line != "" && !strings.HasPrefix(line, "#") {
			out[strings.SplitN(line, ":", 2)[0]] = true
		}
	}
	return out, sc.Err()
}
