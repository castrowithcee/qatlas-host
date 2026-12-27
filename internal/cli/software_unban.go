package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func newSoftwareUnbanCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "unban fail2ban <jail> <address> | unban crowdsec <address>",
		Short: "Lift the ban of an address in fail2ban or CrowdSec (needs root)",
		Long: "unban lifts the ban of one address, as root, in the tool that the column Tool of 'qhost software bans' names.\n" +
			"For fail2ban give the jail and the address: fail2ban-client lifts it in that jail, because the socket of\n" +
			"fail2ban is open to root only; the undo bans the address again for the full ban time of the jail, in the\n" +
			"jail qhost-block of the action address.block for the time the block had left. For CrowdSec give the address:\n" +
			"cscli deletes every ban decision for exactly that address, also one from the shared block list of CrowdSec;\n" +
			"the undo bans it again with cscli for the time its ban had left. A range is not lifted by qhost, because\n" +
			"cscli matches a range by what it contains, never exactly. It shows the sentence and the exact command\n" +
			"and asks; --confirm skips the question. The change is a journal entry that 'sudo qhost host undo'\n" +
			"takes back. A tool that is not installed or not running, a jail that fail2ban does not know and an address\n" +
			"that is not banned are refused with a message.",
		Args: func(_ *cobra.Command, args []string) error {
			switch {
			case len(args) == 3 && args[0] == control.BanToolFail2ban, len(args) == 2 && args[0] == control.BanToolCrowdSec:
				return nil
			}
			return usageFailure("give fail2ban with a jail and an address, or crowdsec with an address",
				"Run 'qhost software bans' for the tool, the jail and the address.")
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("software unban"); err != nil {
				return err
			}
			action := hostchange.ActionFail2banUnban
			if args[0] == control.BanToolCrowdSec {
				action = hostchange.ActionCrowdSecUnban
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: append([]string{action}, args[1:]...), question: "Lift the ban of " + args[len(args)-1] + " in " + args[0] + "?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
