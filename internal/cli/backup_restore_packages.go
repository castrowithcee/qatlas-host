package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// restoreSources and restoreHere read the sources of a snapshot and this server; tests replace both.
var (
	restoreSources = hostchange.CheckRestoreSources
	restoreHere    = pkgmgr.SystemEnv
)

const backupRestorePackagesLong = "restore-packages brings the package sources and packages of the old server back from a snapshot. It reads the\n" +
	"description of the old host in the snapshot and lists every entry: the files of foreign package sources (of\n" +
	"Debian, Ubuntu or the RHEL family) and the packages chosen there by hand. state says whether an entry is new\n" +
	"here, present or unusable; selected says whether the step takes it over; reason says why not.\n\n" +
	"With --confirm it runs the action backup.restore-packages as root: it sets up the selected sources, each after\n" +
	"its signing keys, and then installs the selected packages, and reports each entry as applied, present or skipped\n" +
	"with the reason. Without --confirm it changes nothing and stops with exit code 2.\n\n" +
	"What is here is never replaced: a file of the same name, a source that is set up already, an installed package.\n" +
	"No package is removed. A package that no source offers is named and the others are installed. A source that the\n" +
	"package lists cannot be loaded with is removed again. Not taken over are sources of the distribution, sources\n" +
	"without a signing key of their own or that switch the check of signatures off, and kernels, drivers, the boot\n" +
	"loader and packages of the provider. Sources of another distribution or release are left out unless you name\n" +
	"them with --add, as are the packages of the software recipes.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. A second run changes nothing twice. The\n" +
	"snapshot counts as foreign input; an agent cannot run this command."

func newBackupRestorePackagesCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-packages", "Set up the package sources and packages of the old server from a snapshot (needs root)",
		backupRestorePackagesLong, hostchange.ActionBackupRestorePackages, packageStep)
}

// newRestoreStepCommand is the command of one step of the restore of a host: it lists the entries of the step with the
// choice of the person and, when confirmed, runs the action with the chosen ones.
func newRestoreStepCommand(program *cobracli.Program, use, short, long, actionID string, step restoreStep) *cobra.Command {
	return newRestoreStepWith(program, use, short, long, actionID, step, restoreOptions{})
}

// restoreStep lists the entries of a step.
type restoreStep func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error)

// restoreOptions is what some steps need besides.
type restoreOptions struct {
	// secret reads the secret input of the action for the chosen entries once the run is confirmed; nil means none.
	secret func(c *cobra.Command, chosen []string) ([]byte, error)
	// scrub removes what secret read from a text.
	scrub func(string) string
	// deadline says that the root helper takes the change back unless a new login confirms it; the command then has
	// --revert-after.
	deadline bool
}

// newRestoreStepWith is newRestoreStepCommand with options.
func newRestoreStepWith(program *cobracli.Program, use, short, long, actionID string, step restoreStep, opts restoreOptions) *cobra.Command {
	s := &restoreStepRun{use: use, action: actionID, step: step, opts: opts}
	usage := use + " <target> <snapshot> [--skip <id>]... [--add <id>]..."
	if opts.deadline {
		usage += " [--revert-after <duration>]"
	}
	cmd := &cobra.Command{
		Use:   usage,
		Short: short,
		Long:  long,
		Args:  cobra.ExactArgs(2),
		RunE:  func(c *cobra.Command, args []string) error { return s.run(c, program, args[0], args[1]) },
	}
	cmd.Flags().StringArrayVar(&s.choice.Skip, "skip", nil, "leave out the entry with this id (repeatable)")
	cmd.Flags().StringArrayVar(&s.choice.Add, "add", nil, "take the entry with this id although it is left out by default (repeatable)")
	cmd.Flags().BoolVar(&s.list, "list", false, "only list the entries, also when none is chosen, without the commands and with exit code 0")
	if opts.deadline {
		cmd.Flags().DurationVar(&s.revertAfter, "revert-after", 0, "take the change back after this time unless a new login confirms it (default 10m)")
	}
	s.gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// restoreStepRun is one call of the command of a step.
type restoreStepRun struct {
	use, action string
	step        restoreStep
	opts        restoreOptions
	gate        *cobracli.Gate
	choice      hostrestore.Selection
	revertAfter time.Duration
	list        bool
}

func (s *restoreStepRun) run(c *cobra.Command, program *cobracli.Program, target, snapshot string) error {
	if err := requireRoot("backup " + s.use); err != nil {
		return err
	}
	unconfirmed := s.gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
	if s.list && unconfirmed == nil {
		return usageFailure("--list changes nothing and takes no --confirm", "Leave one of both out.")
	}
	entries, err := s.step(c.Context(), target, snapshot)
	if err != nil {
		if unconfirmed == nil {
			noteGuided(c, s.begin(c, target, snapshot).Fail(err.Error()))
		}
		return restoreReadFailure(err)
	}
	if entries, err = s.choice.Apply(entries); err != nil {
		return usageFailure(err.Error(), "Run the command without --confirm to list the entries with their ids.")
	}
	if s.list {
		return printRestoreEntries(c, program, entries)
	}
	chosen, action := hostrestore.Chosen(entries), hostrestore.Action(s.action, target, snapshot, entries)
	switch {
	case len(chosen) == 0:
		results := hostrestore.Results(entries, nil)
		if unconfirmed == nil {
			noteGuided(c, s.begin(c, target, snapshot).Finish(hostchange.Entry{}, entries, results))
		}
		return printRestoreResults(c, program, results)
	case unconfirmed != nil:
		if err := printRestoreEntries(c, program, entries); err != nil {
			return err
		}
		def, _ := changeEnv.registry().Lookup(s.action)
		return previewChange(c, program, def, action, s.revertAfter, unconfirmed)
	}
	var input []byte
	if s.opts.secret != nil {
		if input, err = s.opts.secret(c, chosen); err != nil {
			return err
		}
	}
	return s.apply(c, program, action, input, entries)
}

// begin tells the guided restore, when one leads this snapshot, that the step runs.
func (s *restoreStepRun) begin(c *cobra.Command, target, snapshot string) *guided.Run {
	run, err := restoreGuide(s.opts.scrub).Begin(s.action, target, snapshot, s.choice)
	noteGuided(c, err)
	return run
}

func packageStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	rec, err := compareRecord(ctx, target, snapshot)
	if err != nil {
		return nil, err
	}
	old, err := hostrestore.Description(rec)
	if err != nil {
		return nil, err
	}
	return hostrestore.Packages(ctx, old, restoreHere(), func(ctx context.Context, files []string) ([]hostchange.SourceCheck, error) {
		return restoreSources(ctx, target, snapshot, files)
	})
}

func restoreReadFailure(err error) error {
	var arg *hostchange.ArgumentError
	if errors.As(err, &arg) {
		return usageFailure(arg.Error(), "Find the target with 'qhost backup target list' and the snapshot with 'qhost backup snapshots'.")
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the step could not be planned: " + err.Error(), Cause: err,
		NextStep: "Check the snapshot with 'sudo qhost backup compare', then run the command again."}
}

// apply runs the action of the step and reports each entry.
func (s *restoreStepRun) apply(c *cobra.Command, program *cobracli.Program, action []string, secret []byte, entries []hostrestore.Entry) error {
	guide := s.begin(c, action[1], action[2])
	journal, err := changeEnv.openJournal()
	if err != nil {
		noteGuided(c, guide.Fail(err.Error()))
		return changeFailed(fmt.Errorf("%s: %w", action[0], err))
	}
	var out bytes.Buffer
	runner := changeEnv.liveRunner(journal, &out)
	runner.RevertAfter = s.revertAfter
	res, err := runner.Apply(c.Context(), action[0], action[1:], secret)
	if err != nil {
		noteGuided(c, guide.Fail(err.Error()))
		if refused, ok := refusedChange(c, program, action[0], err); ok {
			return refused
		}
		return changeFailed(fmt.Errorf("%s: %w", action[0], err))
	}
	if res.Entry.Result != hostchange.ResultApplied {
		noteGuided(c, guide.Fail(res.Entry.Error))
		_, _ = c.ErrOrStderr().Write(out.Bytes())
		return finishChange(c, program, res)
	}
	if res.Warning != "" {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s\n", res.Warning)
	}
	outcomes := hostchange.ParseRestoreOutcomes(out.Bytes())
	if !res.Entry.RevertAt.IsZero() {
		// A change with a deadline stands as a whole and reports no single entries.
		for _, id := range hostrestore.Chosen(entries) {
			outcomes = append(outcomes, hostchange.RestoreOutcome{ID: id, Status: hostchange.RestoreApplied})
		}
		showRevertAt(c, res.Entry)
	}
	results := hostrestore.Results(entries, outcomes)
	noteGuided(c, guide.Finish(res.Entry, entries, results))
	return printRestoreResults(c, program, results)
}

func printRestoreEntries(c *cobra.Command, program *cobracli.Program, entries []hostrestore.Entry) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: hostrestore.EntryColumns, Rows: outputRows(hostrestore.EntryRows(entries))})
}

func printRestoreResults(c *cobra.Command, program *cobracli.Program, results []hostrestore.Result) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: hostrestore.ResultColumns, Rows: outputRows(hostrestore.ResultRows(results))})
}

func outputRows(rows []map[string]any) []output.Row {
	out := make([]output.Row, len(rows))
	for i, r := range rows {
		out[i] = r
	}
	return out
}
