package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/uninstall"
)

// fileCheckCommand is the command the unit starts.
const fileCheckCommand = "file-check"

func newFileCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:    fileCheckCommand,
		Short:  "Look for changed system files with AIDE and write the result",
		Hidden: true,
		Long: "file-check is what " + filecheck.ServiceUnit + " starts as root, once a day and with\n" +
			"'sudo qhost host security check-files'. Without " + filecheck.ConfigPath + ", which the software recipe aide writes,\n" +
			"it does nothing. It lets AIDE read the system files and compares them with the stored state in " + filecheck.StateDir + ".\n" +
			"What an update of packages or qhost itself changed goes into the stored state; every other change stays open until an\n" +
			"administrator accepts it. The first run makes the stored state and reports nothing. It waits while packages are being\n" +
			"installed or qhost changes the host and starts again when that begins meanwhile. It writes " + filecheck.ResultPath + ",\n" +
			"which the host service reads: the time and the outcome of the run and the names of the changed files, never what is in\n" +
			"them. It ends after two hours at the latest. A run that did not get through says so in the result and ends with an\n" +
			"error, unless it was stopped. Needs root.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot(fileCheckCommand); err != nil {
				return err
			}
			gid, err := hostGroup()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			env := keepDomainEnv()
			return filecheck.Check{Env: env, Aide: filecheck.RunAide, Config: filecheck.ConfigPath, Dir: filecheck.StateDir, Group: gid,
				LeaveOut: stackFolders,
				Host:     func(since time.Time) (filecheck.Host, error) { return fileCheckHost(env, since) },
				Changing: func() (bool, time.Time, error) {
					return hostchange.JournalState(changeEnv.journalDir, changeEnv.ownerUID)
				}, Log: os.Stderr}.Run(ctx)
		},
	}
}

// stackFolders are the folders that the deploy services may write, as their drop-ins list them.
func stackFolders() []string {
	var out []string
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(stackFoldersDropIn)), ownunits.Deploy+"*.service.d", filepath.Base(stackFoldersDropIn)))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for line := range strings.Lines(string(data)) {
			if dir, ok := strings.CutPrefix(strings.TrimSpace(line), folderEntry("")); ok {
				out = append(out, dir)
			}
		}
	}
	return out
}

// hostGroup is the group of the host service.
func hostGroup() (int, error) {
	group, err := user.LookupGroup(control.HostEndpoint().Group)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(group.Gid)
}

// fileCheckHost knows what qhost changed after since: by its journal, by the units it writes for itself and by its update.
func fileCheckHost(env pkgmgr.Env, since time.Time) (filecheck.Host, error) {
	changes, err := hostchange.ReadFileChanges(changeEnv.journalDir, changeEnv.ownerUID, since)
	if err != nil {
		return filecheck.Host{}, err
	}
	pages, _ := filepath.Glob("/usr/local/share/man/man1/qhost*")
	own := ownUnitFiles{env: env, backup: hostchange.DefaultBackupHost()}
	return filecheck.Host{
		Explain: func(p string, now filecheck.Now) bool {
			return changes.Explain(p, hostchange.FileNow{Exists: now.Exists, SHA256: now.SHA256, Link: now.Link, UID: now.UID, GID: now.GID,
				Mode: now.Mode & 0o7777, Changed: now.Changed})
		},
		Own: own.writes, Program: version,
		Files: append(append([]string{sudolink.Target, sudolink.Path}, pages...), uninstall.Targets(false, nil)...),
		Scripts: func(ctx context.Context, packages []string) ([]byte, error) {
			return pkgmgr.InstallScripts(ctx, env, packages)
		},
	}, nil
}

// fileCheckAnswers say what 'host security check-files' found and did, by what the unit did before.
var fileCheckAnswers = map[programcheck.State][2]string{
	programcheck.Idle:    {"started", "it runs in the background, after any other heavy task of the host and any installation of packages"},
	programcheck.Waiting: {"waiting", "it was started already and waits for its turn among the heavy tasks of the host"},
	programcheck.Running: {"running", "it runs already, or waits for the end of an installation of packages"},
}

// aideInstalled reports whether the recipe is there; tests replace it.
var aideInstalled = func() bool { _, err := os.Stat(filecheck.ConfigPath); return err == nil }

func newHostSecurityCheckFilesCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "check-files",
		Short: "Look for changed system files with AIDE now (needs root and the software recipe aide)",
		Long: "check-files starts " + filecheck.ServiceUnit + ", which lets AIDE read the system files and compares them with the\n" +
			"stored state. The same service runs once a day, after the comparison of the programs. The first run makes the stored\n" +
			"state and reports nothing. What an update of packages or qhost itself changed goes into the stored state; any other\n" +
			"change is listed by show until accept takes it over. The stored state is on this host: who has the rights of root can\n" +
			"change it too. It never runs beside a backup, a deployment in the maintenance window or the updates of the host and\n" +
			"waits for them. check-files does not wait for the end. The state it prints is started, waiting when a run was started\n" +
			"before and waits for its turn, or running when one is under way; then no second one is started.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host security check-files"); err != nil {
				return err
			}
			if !aideInstalled() {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the software recipe aide is not installed, so there is nothing to look with",
					NextStep: "Install it with 'sudo qhost host apply recipe.install aide'."}
			}
			_, env := programCheckHost()
			state, err := programcheck.Start(c.Context(), func(ctx context.Context, args ...string) ([]byte, error) { return env.Run(ctx, "systemctl", args...) }, filecheck.ServiceUnit)
			if err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the look for changed system files was not started: " + err.Error(), Cause: err,
					NextStep: "Run 'sudo qhost doctor' if the unit is missing, or read 'systemctl status " + filecheck.ServiceUnit + "'."}
			}
			answer := fileCheckAnswers[state]
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "state", Value: answer[0]}, {Name: "note", Value: answer[1]}}})
		},
	}
}

// acceptFiles takes a file or a group of files into the stored state. Only root can do that, so it is done here and not by
// the host service, which gets a line for its action log.
func acceptFiles(c *cobra.Command, program *cobracli.Program, id string) error {
	if err := requireRoot("host security accept " + id); err != nil {
		return err
	}
	gid, err := hostGroup()
	if err != nil {
		return err
	}
	n, err := filecheck.Accept(filecheck.StateDir, id, gid)
	if errors.Is(err, filecheck.ErrNoChange) {
		return &cli.Failure{Code: output.CodeRuntime, Message: id + ": " + err.Error(), Cause: err,
			NextStep: "Run 'qhost host security show' and look at the change again."}
	}
	recordLocal(c, control.LocalSecurityAcceptFiles, err)
	if err != nil {
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "accepted", Value: id}, {Name: "files", Value: n}}})
}

// rescheduleFileCheck is rescheduleProgramCheck for the look for changed system files.
func rescheduleFileCheck(ctx context.Context, s schedule.Schedule) (attempted bool, err error) {
	return retime(ctx, s, filecheck.TimerPath, filecheck.TimerUnit, deploysetup.FileCheckTimer)
}
