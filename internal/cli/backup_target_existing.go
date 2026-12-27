package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// hostName is the name of this host as restic records it; tests replace it.
var hostName = os.Hostname

// askExistingInput asks a person at the terminal for the access and for the key of the repository that exists.
func askExistingInput(c *cobra.Command, t backuptarget.Target, keyFile string, secrets *redact.Redactor) ([]byte, error) {
	term, ok := stdinStream().(*os.File)
	if !ok || !isTerminal(term) {
		return nil, usageFailure("setting up a backup target asks a person at a terminal for the key of its repository, and none is attached",
			"Run the command at a terminal, for example over SSH.")
	}
	access, err := askBackupAccess(c, term, t, keyFile)
	if err != nil {
		return nil, err
	}
	key, err := askHidden(c, term, "Key of the backups in the repository")
	if err != nil {
		return nil, err
	}
	in := backuptarget.Input{Key: key, Access: access}
	for _, s := range in.Secrets() {
		secrets.Add(string(s))
	}
	return json.Marshal(in)
}

// attachedFields reads the snapshots of the target that was just set up. The target stands whatever comes of it, so a
// failure is a warning.
func attachedFields(c *cobra.Command, program *cobracli.Program, name string) []output.Field {
	var out bytes.Buffer
	var fields []output.Field
	journal, err := changeEnv.openJournal()
	if err == nil {
		var res hostchange.Result
		res, err = changeEnv.liveRunner(journal, &out).Apply(c.Context(), hostchange.ActionBackupListSnapshots, []string{name}, nil)
		if err == nil && res.Entry.Result != hostchange.ResultApplied {
			err = fmt.Errorf("%s", res.Entry.Error)
		}
	}
	if err == nil {
		fields, err = snapshotFields(c, program, out.String())
	}
	if err != nil {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the target is set up, but its snapshots could not be read: %v\n"+
			"Run 'sudo qhost backup target snapshots %s --confirm' to read them.\n", err, name)
	}
	return fields
}

// snapshotFields are the snapshots in what the tool printed as fields of a report: all of them in JSON, otherwise their
// number, with the list as a table on standard error. A repository that other hosts use gives a warning there.
func snapshotFields(c *cobra.Command, program *cobracli.Program, out string) ([]output.Field, error) {
	list, err := backuprun.ParseSnapshotOutput(out)
	if err != nil {
		return nil, err
	}
	own, err := hostName()
	if err != nil {
		return nil, err
	}
	rows := make([]control.HostBackupSnapshot, len(list))
	for i, s := range list {
		rows[i] = control.HostBackupSnapshot{ID: s.ID, Time: s.Time, Host: s.Host}
		if s.Summary != nil {
			rows[i].Bytes, rows[i].Added = s.Summary.TotalBytesProcessed, s.Summary.DataAdded
		}
	}
	others := backuprun.OtherHosts(list, own)
	if len(others) > 0 {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the repository also holds snapshots of %s. Each host removes and checks only its own.\n"+
			"Let the hosts save at different times: while one removes old snapshots, the backup of another fails.\n", strings.Join(others, ", "))
	}
	fields := []output.Field{{Name: "snapshots", Value: len(rows)}, {Name: "other_hosts", Value: listValueSep(program.Format(), others, ", ")}}
	if program.Format() == output.FormatJSON {
		fields[0].Value = rows
		return fields, nil
	}
	return fields, output.Encode(c.ErrOrStderr(), output.FormatTable, snapshotRows(rows))
}

func newBackupTargetSnapshotsCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "snapshots <name>",
		Short: "List the snapshots in the repository of a target now, of every host (needs root)",
		Long: "snapshots runs the action backup.list-snapshots as root: restic or borg, the tool of the target, opens the repository\n" +
			"with its key and lists the snapshots of the regular backup of every host that saves there, newest first. It works\n" +
			"for every target, also while the regular backup is off; 'qhost backup snapshots' shows what the last run of the\n" +
			"regular backup saw, without root. With --output json the report holds the list in the field snapshots, otherwise\n" +
			"the list appears on standard error. other_hosts names the hosts besides this one. 'sudo qhost backup browse' and\n" +
			"'restore' take the IDs. It changes nothing. An agent cannot run it.",
		Args: exactlyOne("target name"),
		RunE: func(c *cobra.Command, args []string) error {
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "reading a backup target uses its key, which only a person lets happen",
					NextStep: "Ask the person who runs the host to run 'sudo qhost backup target snapshots " + args[0] + "'."}
			}
			var out bytes.Buffer
			var unread error
			fields := func() (f []output.Field) {
				f, unread = snapshotFields(c, program, out.String())
				return f
			}
			err := runBackupAction(c, program, secrets, gate, hostChange{args: []string{hostchange.ActionBackupListSnapshots, args[0]},
				question: "Open the repository of the backup target " + args[0] + " with its key and list its snapshots?", live: &out, fields: fields})
			if err == nil && unread != nil {
				return changeFailed(fmt.Errorf("the snapshots cannot be read: %w", unread))
			}
			return err
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
