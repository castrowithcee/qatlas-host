package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// neverAccessed stands for a station without an entry in the action log of the retention.
const neverAccessed = "never"

func newControlListCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the control stations with the fingerprint of their key and their latest request",
		Long: "Lists each control station that has a line in the key file of the account " + control.StationUser + ": its id, its role\n" +
			"(read is the only one), the SHA256 fingerprint of its key and the time of its latest request, the newest\n" +
			"entry of the action log that names the station, or " + neverAccessed + " when the log holds none. The key itself is never shown.\n" +
			"Lines that somebody wrote by hand in another form are not stations and are not listed. The host service\n" +
			"answers it; an administrator in the group qhost needs no sudo.",
		Args:    cobra.NoArgs,
		PreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.StationListResult
			if err := hostCall(c, state, control.StationListCommand, nil, &res); err != nil {
				return err
			}
			out := output.Collection{Columns: []string{"id", "role", "fingerprint", "last_access"}}
			for _, s := range res.Stations {
				last := neverAccessed
				if s.LastAccess != nil {
					last = s.LastAccess.UTC().Format(time.RFC3339)
				}
				out.Rows = append(out.Rows, output.Row{"id": s.ID, "role": s.Role, "fingerprint": s.Fingerprint, "last_access": last})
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
		Long: "Runs the action control.remove of 'qhost host apply' as root: it removes the lines of the station from the key\n" +
			"file of the account " + control.StationUser + ", so that its key is not accepted any more and the host service\n" +
			"stops answering a session that is open. Other lines of the file stay as they are, and an id that is not in\n" +
			"the file changes nothing. It first shows the sentence and the exact commands on standard error; without\n" +
			"--confirm it stops there with exit code 2. The journal keeps the previous file, so that 'qhost host undo'\n" +
			"brings the station back. The change is recorded in the action log.",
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
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, []string{hostchange.ActionControlRemove, args[0]}, 0, unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
