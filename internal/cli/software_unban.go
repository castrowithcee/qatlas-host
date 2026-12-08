package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func newSoftwareUnbanCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "unban <jail> <address>",
		Short: "Lift the ban of an address in a jail of fail2ban (needs root)",
		Long: "unban lifts the ban of one address in one jail of fail2ban, as root, because the socket of fail2ban is open\n" +
			"to root only. 'qhost software bans' shows the jail and the address. Without --confirm it shows the sentence and\n" +
			"the exact command and changes nothing (exit code 2). The change is a journal entry that 'sudo qhost host undo'\n" +
			"takes back by banning the address again, for the full ban time of the jail. A jail that fail2ban does not know,\n" +
			"an address that is not banned there and a host without fail2ban are refused with a message.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("software unban"); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, append([]string{hostchange.ActionFail2banUnban}, args...), 0, unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
