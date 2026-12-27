package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// neverAccessed stands for a station without an entry in the action log of the retention.
const neverAccessed = "never"

func newControlListCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the control stations with the fingerprint of their key and their latest request",
		Long: "Lists each control station that has a line in a key file of the accounts " + control.StationUser + " (role read) and\n" +
			control.StationProposeUser + " (role propose): its id, its role, the SHA256 fingerprint of its key and the time of its\n" +
			"latest request, the newest entry of the action log that names the station, or " + neverAccessed + " when the log holds none.\n" +
			"keeps_backup_keys says whether it keeps the keys of the backup targets of this host, which the invitation decided;\n" +
			"to change that, remove the station and invite it again. The key itself is never shown. Lines that somebody wrote by hand in another form are not stations and are not\n" +
			"listed. The host service answers it; an administrator in the group qhost needs no sudo.",
		Args:    cobra.NoArgs,
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.StationListResult
			if err := hostCall(c, state, control.StationListCommand, nil, &res); err != nil {
				return err
			}
			out := output.Collection{Columns: []string{"id", "role", "fingerprint", "last_access", "keeps_backup_keys"}}
			for _, s := range res.Stations {
				last := neverAccessed
				if s.LastAccess != nil {
					last = s.LastAccess.UTC().Format(time.RFC3339)
				}
				out.Rows = append(out.Rows, output.Row{"id": s.ID, "role": s.Role, "fingerprint": s.Fingerprint, "last_access": last,
					"keeps_backup_keys": s.KeepsBackupKeys})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), out)
		},
	}
}

func newControlRemoveCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove <station-id>",
		Short: "End the access of a control station by removing its key line (needs root)",
		Long: "Runs the action control.remove of 'qhost host apply' as root: it finds the key file that holds the station, that\n" +
			"of the account " + control.StationUser + " or " + control.StationProposeUser + ", and removes its lines there, so that its key is not\n" +
			"accepted any more and the host service stops answering a session that is open. Other lines of the file stay as\n" +
			"they are, and an id that is in neither file changes nothing. Its permissions ('qhost control permission') are\n" +
			"removed too and do not come back with an undo. It first shows the sentence and the exact commands\n" +
			"on standard error; without --confirm it stops there with exit code 2. The journal keeps the previous file, so\n" +
			"that 'qhost host undo' brings the station back. The change is recorded in the action log.",
		Args:    exactlyOne("station id"),
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("control remove"); err != nil {
				return err
			}
			if !control.ValidStationID(args[0]) {
				return usageFailure("the id of a control station has 1 to 32 lowercase letters, digits and dashes",
					"List the stations with 'qhost control list'.")
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionControlRemove, args[0]}, question: "End the access of the control station " + args[0] + " to this host?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
