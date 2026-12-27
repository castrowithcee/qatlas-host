package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// The commands live under 'vpn' because closing SSH needs the VPN and an admin looks for it there; 'host ssh' only shows.
func newVPNSSHCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ssh",
		Short: "Close SSH to the outside so that only the VPN reaches it, or open it again",
		Long: "SSH stays open to everyone unless you close it. With the VPN set up, 'close' lets only the network of the VPN reach SSH,\n" +
			"and 'open' lets everyone in again. See 'qhost help vpn-ssh'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newVPNSSHCloseCommand(program, secrets), newVPNSSHOpenCommand(program, secrets))
	return cmd
}

func newVPNSSHCloseCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var revertAfter time.Duration
	cmd := &cobra.Command{
		Use:   "close [--revert-after <time>]",
		Short: "Let only the VPN reach SSH, taken back after a deadline unless confirmed (needs root)",
		Long: "Runs the action " + hostchange.ActionSSHCloseExternal + " as root: adds a ufw or firewalld rule that lets only the network of your VPN in on the\n" +
			"port of the SSH server, with a reason, and deletes the rule that lets everyone in. The network comes from " + vpnhub.StatePath + ";\n" +
			"the host must be the hub or a member of your VPN, and ufw or firewalld must lead the firewall. Logins that are open stay open.\n" +
			"If the VPN stops working, nobody can log in over the network any more: only the console of your provider gets you back in.\n" +
			"The change is taken back after 10 minutes (--revert-after sets another time) unless you confirm it: open a new SSH login\n" +
			"through the VPN and run 'sudo qhost host confirm <journal-id>' there. A login from outside the VPN cannot confirm.\n" +
			"Without --confirm it shows the sentence and the commands and exits with code 2. 'qhost vpn ssh open' or 'sudo qhost host undo'\n" +
			"let everyone in again.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("vpn ssh close"); err != nil {
				return err
			}
			st, err := vpnhub.Read(vpnEnv.statePath)
			if err != nil {
				return hostError("vpn ssh close", err)
			}
			network, err := hostchange.SSHExternalNetwork(st)
			if err != nil {
				return hostError("vpn ssh close", err)
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionSSHCloseExternal, network.String()}, question: "Let only the VPN reach the SSH server of this host?", revertAfter: revertAfter})
		},
	}
	cmd.Flags().DurationVar(&revertAfter, "revert-after", 0, "take the change back after this time unless a login through the VPN confirms it (default 10m)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newVPNSSHOpenCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var network string
	cmd := &cobra.Command{
		Use:   "open [--network <cidr>]",
		Short: "Let everyone reach SSH again (needs root)",
		Long: "Runs the action " + hostchange.ActionSSHOpenExternal + " as root: adds the ufw or firewalld rule that lets everyone in on the port of the SSH server\n" +
			"and deletes the rule that lets only the VPN in. It works at any time, has no deadline and needs no confirmation. The network\n" +
			"is that of your VPN; --network names it when the VPN is gone. Only a rule that 'qhost vpn ssh close' made is deleted.\n" +
			"Without --confirm it shows the sentence and the commands and exits with code 2.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("vpn ssh open"); err != nil {
				return err
			}
			if network == "" {
				st, err := vpnhub.Read(vpnEnv.statePath)
				if err != nil {
					return hostError("vpn ssh open", err)
				}
				n, err := hostchange.SSHExternalNetwork(st)
				if err != nil {
					return usageFailure("this host has no VPN, so qhost does not know the network of the rule",
						"Name the network of the rule that closed SSH with --network, for example "+vpnhub.DefaultNetwork+".")
				}
				network = n.String()
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionSSHOpenExternal, network}, question: "Let everyone reach the SSH server of this host again?"})
		},
	}
	cmd.Flags().StringVar(&network, "network", "", "network of the rule that closed SSH (default: the network of the VPN)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
