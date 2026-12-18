package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
)

// dumpsSummaryPath is where the run leaves its summary for the host service; tests point it elsewhere.
var dumpsSummaryPath = backuprun.DumpsPath

const backupDumpsLong = "dumps asks every deploy service of the host, the one of the system engine and the instance of each rootless\n" +
	"engine, to dump the databases of its stacks now, while they run. A deploy service knows a database by the image\n" +
	"of its container: PostgreSQL (pg_dumpall), MariaDB and MySQL (mariadb-dump or mysqldump --all-databases\n" +
	"--single-transaction), MongoDB (mongodump --archive) and Redis (BGSAVE and a copy of its file), in the official\n" +
	"images, those of Bitnami and common images built on them. It runs the dump tool inside the container with the\n" +
	"environment of the container, which is where the tool finds the password; no password is an argument or reaches\n" +
	"a log. Each deploy service keeps the last dump of each database in the folder dumps of its state folder, a\n" +
	"folder per stack, readable by the service only, with result.json of the run; the regular backup saves it with\n" +
	"the state of qhost. The service of the regular backup runs this command as root before every backup; a dump that\n" +
	"fails does not stop the backup, which then saves the files of that database as they are. The command needs\n" +
	"root, lists every database with its state and ends with an error when a dump failed or a deploy service could\n" +
	"not be asked. While a backup runs, it also records for the backup which user and group IDs the containers of each\n" +
	"rootless engine have on this host, with its stacks and their folders, so that they can be restored on another host;\n" +
	"an engine that cannot be asked keeps its last record, and a warning names it.\n\n" +
	"dumps --last changes nothing and needs no root: it asks every deploy service how each of its stacks has its data\n" +
	"saved consistently and what the last run did for it. way is dump (a database known by the image, dumped while it\n" +
	"runs), command (the stack setting backup.database runs backup.command while the stack runs), stop (the setting\n" +
	"stops the stack for a short while to copy its data; downtime_ms is how long the last copy took) or files (the\n" +
	"backup saves the files as they are). state is saved, failed or skipped for the stack in the last run, empty when\n" +
	"the last run did not touch it. It shows no dump content and no credential. 'qhost backup status' names the dumps\n" +
	"that failed before the last backup."

func newBackupDumpsCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var last bool
	cmd := &cobra.Command{
		Use:   "dumps [--last]",
		Short: "Dump the databases of the stacks of every deploy service now, without stopping them (needs root); --last shows how each stack is saved",
		Long:  backupDumpsLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if last {
				return showLastDumps(c, program, state)
			}
			if err := requireRoot("backup dumps"); err != nil {
				return err
			}
			targets, err := folders.engineTargets()
			if err != nil {
				return err
			}
			replies := askEach[control.BackupDumpsResult](c.Context(), control.BackupDumpsTimeout+time.Minute, targets,
				control.BackupDumpsCommand, nil)
			rows, failed := dumpRows(c, replies)
			writeDumpsSummary(c, replies)
			recordEngines(c, targets)
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{
				Columns: []string{"engine", "stack", "service", "kind", "state", "size", "file", "error"}, Rows: rows}); err != nil {
				return err
			}
			if len(failed) > 0 {
				return &cli.Failure{Code: output.CodeRuntime, Message: "no dump of " + strings.Join(failed, ", ") +
					"; the backup saves the files of those databases as they are",
					NextStep: "Read the error of each one above and the log of the deploy service, fix the cause and run the command again."}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&last, "last", false, "only show how each stack is saved and what the last run did; reads only, needs no root")
	return cmd
}

// dumpRows lists every dump of every deploy service that answered and names what failed: a dump as stack/service
// of its engine, a deploy service that could not be asked by its engine.
func dumpRows(c *cobra.Command, replies []engineReply[control.BackupDumpsResult]) (rows []output.Row, failed []string) {
	rows = []output.Row{}
	for _, r := range replies {
		if r.err != nil {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the deploy service of the %s engine could not be asked (%s); "+
				"its databases are not dumped\n", r.target.id(), briefReason(r.err))
			failed = append(failed, "the databases of the "+r.target.id()+" engine")
			continue
		}
		for _, d := range r.value.Dumps {
			rows = append(rows, output.Row{"engine": r.target.id(), "stack": d.Stack, "service": d.Service, "kind": d.Kind,
				"state": d.State, "size": d.Size, "file": d.File, "error": d.Error})
			if d.State == control.DumpFailed {
				failed = append(failed, strings.TrimSuffix(d.Stack+"/"+d.Service, "/")+" ("+r.target.id()+")")
			}
		}
	}
	return rows, failed
}

// writeDumpsSummary leaves the host service, which cannot read what the deploy services keep, what failed: stack,
// service, kind and state of each entry, never a text of a container. A summary that cannot be written is a
// warning, since the backup runs on either way; a host without the state folder of the backup has none to tell.
func writeDumpsSummary(c *cobra.Command, replies []engineReply[control.BackupDumpsResult]) {
	sum := backuprun.Dumps{Finished: time.Now().UTC(), Entries: []backuprun.DumpEntry{}}
	for _, r := range replies {
		if r.err != nil {
			sum.Entries = append(sum.Entries, backuprun.DumpEntry{Engine: r.target.id(), State: backuprun.DumpUnreachable})
			continue
		}
		for _, d := range r.value.Dumps {
			sum.Entries = append(sum.Entries, backuprun.DumpEntry{Engine: r.target.id(), Stack: d.Stack, Service: d.Service, Kind: d.Kind, State: d.State})
		}
	}
	if err := backuprun.WriteDumps(dumpsSummaryPath, sum); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the summary of the dumps could not be written (%s); the host service cannot report failed dumps\n", briefReason(err))
	}
}
