package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

// backupSettingsFile is the file of the settings of the regular backup; tests replace it.
var backupSettingsFile = func() string { return backuprun.SettingsPath }

var backupEnableLong = "enable runs the action backup.enable as root: it switches the regular backup of the host on to the target, at\n" +
	"the time of the backup place of the schedule ('qhost schedule show'). It writes the service " + backuprun.ServicePath + "\n" +
	"and the timer " + backuprun.TimerPath + " and starts the timer; switching it on again replaces them, with another\n" +
	"target too. The system runs each backup: restic as root in a sandbox that reads every file, writes only its cache\n" +
	backuprun.CacheDir + ", its result " + backuprun.ResultPath + " and, for a folder on the host, the folder of the target, and reaches only the target, with the key and\n" +
	"the access of the target through LoadCredentialEncrypted=. It waits for its turn among the heavy tasks of the host\n" +
	"(" + backuprun.HeavyTurn + "), lets every deploy service dump the databases of its stacks ('qhost backup dumps') and\n" +
	"describes the host ('qhost backup describe'), the two steps that run qhost, as root outside the sandbox; a failed\n" +
	"step does not stop the backup. It saves the list of the installed packages, the description of the host, a consistent\n" +
	"copy of the history database of the host service and the scope, and then removes the snapshots beyond the retention\n" +
	"with restic forget --prune. The scope is " + strings.Join(backuprun.DefaultInclude, ", ") + "; the machine key of the\n" +
	"vault, the backups of the stacks before an update, the files of qhost in /usr/local and caches are always left out.\n" +
	"'qhost backup settings' extends the scope, leaves out more and sets the retention. It shows the sentence and the commands and asks; --confirm skips the question, for scripts and agents."

func newBackupRegularCommands(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) []*cobra.Command {
	enable := backupChangeCommand(program, secrets, &cobra.Command{
		Use:   "enable <target>",
		Short: "Switch the regular backup of the host on to a target, at the backup place of the schedule (needs root)",
		Long:  backupEnableLong,
		Args:  exactlyOne("target name"),
	}, backupEnableArgs, "Switch the regular backup of this host on to the target %s?")
	disable := backupChangeCommand(program, secrets, &cobra.Command{
		Use:   "disable",
		Short: "Switch the regular backup of the host off (needs root)",
		Long: "disable runs the action backup.disable as root: it stops and disables the timer " + backuprun.TimerUnit + " and deletes\n" +
			"it and the service. A backup that runs at that moment still ends. The settings, the targets and the snapshots at\n" +
			"the targets stay. An agent cannot propose it.",
		Args: cobra.NoArgs,
	}, func([]string) ([]string, error) { return []string{hostchange.ActionBackupDisable}, nil }, "Switch the regular backup of this host off?")
	run := backupChangeCommand(program, secrets, &cobra.Command{
		Use:   "run",
		Short: "Start the regular backup now, out of its place (needs root)",
		Long: "run runs the action backup.run as root: systemctl start --no-block starts " + backuprun.ServiceUnit + " now. It\n" +
			"waits for its turn among the heavy tasks, saves the scope and keeps the retention like a backup at its place, in\n" +
			"the background; its result appears in " + backuprun.ResultPath + ". The regular backup must be switched on.",
		Args: cobra.NoArgs,
	}, func([]string) ([]string, error) { return []string{hostchange.ActionBackupRun}, nil }, "Start the regular backup of this host now?")
	return append([]*cobra.Command{enable, disable, run, newBackupSettingsCommand(program, secrets), newBackupDumpsCommand(program, state), newBackupDescribeCommand(program), newBackupInEngineCommand()},
		newBackupReadCommands(program, state)...)
}

// backupChangeCommand makes cmd run the action whose arguments args builds, as root, like 'host apply'. The arguments of
// the command line stand for %s in question.
func backupChangeCommand(program *cobracli.Program, secrets *redact.Redactor, cmd *cobra.Command,
	args func([]string) ([]string, error), question string) *cobra.Command {
	var gate *cobracli.Gate
	cmd.RunE = func(c *cobra.Command, given []string) error {
		if err := requireRoot("backup " + c.Name()); err != nil {
			return err
		}
		action, err := args(given)
		if err != nil {
			return err
		}
		return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: action, question: strings.ReplaceAll(question, "%s", strings.Join(given, " "))})
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// backupEnableArgs takes the time of the backup place from the schedule of the host.
func backupEnableArgs(given []string) ([]string, error) {
	days, start, zone, err := backupPlace()
	if err != nil {
		return nil, err
	}
	return append([]string{hostchange.ActionBackupEnable}, hostchange.BackupEnableArgs(given[0], days, start, zone)...), nil
}

// backupPlace reads the weekdays, the start (minutes after midnight) and the zone of the backup place of the schedule.
func backupPlace() ([]string, int, string, error) {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return nil, 0, "", scheduleFailure(err, "the schedule cannot be read: ")
	}
	for _, p := range s.Places() {
		if p.Name == schedule.PlaceBackup {
			return p.Days.Names(), p.Start, s.Zone, nil
		}
	}
	return nil, 0, "", &cli.Failure{Code: output.CodeRuntime, Message: "the schedule has no backup place"}
}

func newBackupSettingsCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var include, exclude []string
	var daily, weekly, monthly, checkPercent, checkFiles int
	cmd := &cobra.Command{
		Use:   "settings [--include <path>]... [--exclude <path>]... [--keep-daily <n>] [--keep-weekly <n>] [--keep-monthly <n>] [--check-percent <n>] [--check-files <n>]",
		Short: "Change what the regular backup saves and leaves out and how many snapshots it keeps (needs root)",
		Long: "settings runs the action backup.settings as root. --include adds a path to the scope and --exclude leaves a path\n" +
			"out, each repeatable; a given list replaces the one before, and --include '' or --exclude '' empties it. A path\n" +
			"is absolute and clean, of letters, digits, . _ / @ + - and the wildcard *. --keep-daily, --keep-weekly and\n" +
			"--keep-monthly set how many daily, weekly and monthly snapshots restic forget keeps (7, 4 and 12 at first).\n" +
			"--check-percent (5 at first, 1 to 100) is the share of the data in the repository that the weekly check reads with\n" +
			"restic check, and --check-files (5 at first, 1 to 100) the number of random files of the last snapshot it\n" +
			"restores and compares; 0 returns to the first value.\n" +
			"What is not given stays. It writes " + backuprun.SettingsPath + " and, while the regular backup is switched on,\n" +
			"its services, which the next run uses. An agent cannot propose it.",
		Args: cobra.NoArgs,
	}
	flags := cmd.Flags()
	flags.StringArrayVar(&include, "include", nil, "path to save besides the scope; repeatable")
	flags.StringArrayVar(&exclude, "exclude", nil, "path to leave out; repeatable")
	flags.IntVar(&daily, "keep-daily", 0, "number of daily snapshots to keep")
	flags.IntVar(&weekly, "keep-weekly", 0, "number of weekly snapshots to keep")
	flags.IntVar(&monthly, "keep-monthly", 0, "number of monthly snapshots to keep")
	flags.IntVar(&checkPercent, "check-percent", 0, "share of the data the weekly check reads, in percent")
	flags.IntVar(&checkFiles, "check-files", 0, "number of random files the weekly check restores")
	return backupChangeCommand(program, secrets, cmd, func([]string) ([]string, error) {
		s, _, err := backuprun.ReadSettings(backupSettingsFile())
		if err != nil {
			return nil, &cli.Failure{Code: output.CodeRuntime, Message: "the settings of the regular backup cannot be read: " + err.Error(),
				NextStep: "A damaged file is never changed; fix it or move it aside.", Cause: err}
		}
		nonEmpty := func(l []string) []string { return slices.DeleteFunc(l, func(p string) bool { return p == "" }) }
		if flags.Changed("include") {
			s.Include = nonEmpty(include)
		}
		if flags.Changed("exclude") {
			s.Exclude = nonEmpty(exclude)
		}
		for _, k := range []struct {
			flag  string
			value int
			keep  *int
		}{{"keep-daily", daily, &s.Keep.Daily}, {"keep-weekly", weekly, &s.Keep.Weekly}, {"keep-monthly", monthly, &s.Keep.Monthly}} {
			if flags.Changed(k.flag) {
				*k.keep = k.value
			}
		}
		if flags.Changed("check-percent") {
			s.CheckPercent = checkPercent
		}
		if flags.Changed("check-files") {
			s.CheckFiles = checkFiles
		}
		if err := s.Validate(); err != nil {
			return nil, usageFailure(err.Error(), "Correct the value; see 'qhost backup settings --help'.")
		}
		return append([]string{hostchange.ActionBackupSettings}, s.Args()...), nil
	}, "Write these settings of the regular backup?")
}
