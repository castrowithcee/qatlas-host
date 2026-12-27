package cli

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// persistenceScanner is the look of the root helper on this host. The scanner knows neither the units of qhost nor its
// journal; both come from here.
func persistenceScanner() *persistence.Scanner {
	env := keepDomainEnv()
	own := ownUnitFiles{env: env, backup: hostchange.DefaultBackupHost()}
	return &persistence.Scanner{Env: env, Own: own.writes, Changes: func() (bool, func(time.Time, bool) string, error) {
		return hostchange.ChangeTimes(changeEnv.journalDir, changeEnv.ownerUID)
	}}
}

// keepDomainEnv is this host for a unit with NoNewPrivileges, with which SELinux refuses rpm its own domain and logs that.
func keepDomainEnv() pkgmgr.Env {
	env := pkgmgr.SystemEnv()
	run := env.Run
	env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		name, args = selinux.Host{}.KeepDomain(name, args)
		return run(ctx, name, args...)
	}
	return env
}

// ownUnitFiles knows what qhost writes into the folders of systemd. A name alone proves nothing, since anybody with root
// can call a unit qhost-something, so the content has to be the one this version writes.
type ownUnitFiles struct {
	env    pkgmgr.Env
	backup hostchange.BackupHost
}

// fixedUnitFiles are the units and drop-ins whose content never depends on the host.
func fixedUnitFiles() map[string]string {
	out := map[string]string{
		doctor.HostUnitPath:              string(packaging.HostUnit),
		deploysetup.UnitPath():           string(packaging.DeployUnit),
		deploysetup.TemplatePath():       string(packaging.DeployInstanceUnit),
		deploysetup.HookUnitPath():       string(packaging.HookUnit),
		deploysetup.HeavyTurnUnitPath():  string(packaging.HeavyTurnUnit),
		deploysetup.HelperTemplatePath(): string(packaging.HelperServiceUnit),
		hostfirewall.ContainerUnitPath:   hostfirewall.ContainerUnitContent,
		programcheck.ServicePath:         string(packaging.ProgramCheckUnit),
		filecheck.ServicePath:            string(packaging.FileCheckUnit),
		hostvault.DropInPath:             hostvault.DropInContent,
		backuprun.CheckTimerPath:         backuprun.CheckTimer(),
	}
	for _, r := range append(deploysetup.StationRunners(), deploysetup.BreakInReaction()) {
		out[r.TemplatePath] = string(r.TemplateUnit)
	}
	return out
}

func (o ownUnitFiles) writes(file string, content []byte) bool {
	if !strings.Contains(file, ownunits.Host) {
		return false
	}
	if roothelper.WritesOrder(file, content) {
		return true
	}
	text := string(content)
	if want, ok := fixedUnitFiles()[file]; ok {
		return text == want
	}
	if path.Base(file) == path.Base(stackFoldersDropIn) {
		unit := strings.TrimSuffix(path.Base(path.Dir(file)), ".d")
		return ownunits.Is(unit) && strings.HasPrefix(unit, ownunits.Deploy) && onlyFolderEntries(text)
	}
	return text == o.timed(file, text) || o.backup.WritesService(file, content)
}

// timed is the file at path as qhost writes it for the start time that text has, or "" for any other path: the schedule
// moves these files, so the time is taken as it is.
func (o ownUnitFiles) timed(file, text string) string {
	calendar := ""
	for line := range strings.Lines(text) {
		if v, ok := strings.CutPrefix(line, "OnCalendar="); ok && strings.TrimSpace(v) != "" {
			calendar = strings.TrimSuffix(v, "\n")
		}
	}
	switch file {
	case backuprun.TimerPath:
		return backuprun.Timer(calendar)
	case programcheck.TimerPath:
		return programcheck.Timer(calendar)
	case filecheck.TimerPath:
		return filecheck.Timer(calendar)
	}
	be := pkgmgr.Detect(o.env)
	if be == nil || be.AutoSpec().Files == nil {
		return ""
	}
	for _, f := range be.AutoSpec().Files(pkgmgr.AutoSettings{Select: pkgmgr.SelectAll}, calendar) {
		if f.Path == file {
			return f.Content
		}
	}
	return ""
}

// onlyFolderEntries reports whether the drop-in of the stack folders holds nothing but folders the service may write.
func onlyFolderEntries(text string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line != "" && line != "[Service]" && (!strings.HasPrefix(line, folderEntry("/")) || strings.HasSuffix(line, `\`)) {
			return false
		}
	}
	return true
}
