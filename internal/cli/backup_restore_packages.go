package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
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
	return newSecretRestoreStepCommand(program, use, short, long, actionID, step, nil)
}

// restoreStep lists the entries of a step.
type restoreStep func(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error)

// newSecretRestoreStepCommand is newRestoreStepCommand for an action with a secret input, which secret reads for the
// chosen entries once the run is confirmed; nil means the action takes none.
func newSecretRestoreStepCommand(program *cobracli.Program, use, short, long, actionID string, step restoreStep,
	secret func(c *cobra.Command, chosen []string) ([]byte, error)) *cobra.Command {
	var gate *cobracli.Gate
	var choice hostrestore.Selection
	cmd := &cobra.Command{
		Use:   use + " <target> <snapshot> [--skip <id>]... [--add <id>]...",
		Short: short,
		Long:  long,
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("backup " + use); err != nil {
				return err
			}
			entries, err := step(c.Context(), args[0], args[1])
			if err != nil {
				return restoreReadFailure(err)
			}
			if entries, err = choice.Apply(entries); err != nil {
				return usageFailure(err.Error(), "Run the command without --confirm to list the entries with their ids.")
			}
			chosen := hostrestore.Chosen(entries)
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			action := append([]string{actionID, args[0], args[1]}, chosen...)
			switch {
			case len(chosen) == 0:
				return printRestoreResults(c, program, hostrestore.Results(entries, nil))
			case unconfirmed != nil:
				if err := printRestoreEntries(c, program, entries); err != nil {
					return err
				}
				def, _ := changeEnv.registry().Lookup(action[0])
				return previewChange(c, program, def, action, 0, unconfirmed)
			}
			var input []byte
			if secret != nil {
				if input, err = secret(c, chosen); err != nil {
					return err
				}
			}
			return runRestoreStep(c, program, action, input, entries)
		},
	}
	cmd.Flags().StringArrayVar(&choice.Skip, "skip", nil, "leave out the entry with this id (repeatable)")
	cmd.Flags().StringArrayVar(&choice.Add, "add", nil, "take the entry with this id although it is left out by default (repeatable)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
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

// runRestoreStep runs the action of a step of the restore of a host and reports each entry.
func runRestoreStep(c *cobra.Command, program *cobracli.Program, action []string, secret []byte, entries []hostrestore.Entry) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return changeFailed(fmt.Errorf("%s: %w", action[0], err))
	}
	var out bytes.Buffer
	res, err := changeEnv.liveRunner(journal, &out).Apply(c.Context(), action[0], action[1:], secret)
	if err != nil {
		if refused, ok := refusedChange(c, program, action[0], err); ok {
			return refused
		}
		return changeFailed(fmt.Errorf("%s: %w", action[0], err))
	}
	if res.Entry.Result != hostchange.ResultApplied {
		_, _ = c.ErrOrStderr().Write(out.Bytes())
		return finishChange(c, program, res)
	}
	if res.Warning != "" {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: %s\n", res.Warning)
	}
	return printRestoreResults(c, program, hostrestore.Results(entries, hostchange.ParseRestoreOutcomes(out.Bytes())))
}

func printRestoreEntries(c *cobra.Command, program *cobracli.Program, entries []hostrestore.Entry) error {
	rows := make([]output.Row, len(entries))
	for i, e := range entries {
		rows[i] = output.Row{"id": e.ID, "kind": e.Kind, "name": e.Name, "detail": e.Detail, "state": string(e.State),
			"selected": compareYesNo(e.Selected), "reason": e.Reason}
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
		Columns: []string{"id", "kind", "name", "detail", "state", "selected", "reason"}, Rows: rows})
}

func printRestoreResults(c *cobra.Command, program *cobracli.Program, results []hostrestore.Result) error {
	rows := make([]output.Row, len(results))
	for i, r := range results {
		rows[i] = output.Row{"id": r.ID, "kind": r.Kind, "name": r.Name, "status": r.Status, "reason": r.Reason}
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
		Columns: []string{"id", "kind", "name", "status", "reason"}, Rows: rows})
}
