package cli

import (
	"context"
	"math/rand/v2"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// sshEffective reads the settings sshd uses, and suggestSSHPort picks a free port for SSH. Tests replace them so no
// real sshd or chance is involved.
var (
	sshEffective   = hostadmin.ReadSSHEffective
	suggestSSHPort = func() (int, error) { return hostchange.SuggestSSHPort(os.DirFS("/"), rand.IntN) }
	// sshLedFirewall names the firewall qhost opens and closes ports in, ufw or firewalld, empty for none.
	sshLedFirewall = func(ctx context.Context) string {
		env := hostfirewall.SystemEnv()
		switch {
		case hostfirewall.PleskLeads(env.FS):
		case hostfirewall.UFWEnabled(ctx, env):
			return "ufw"
		case hostfirewall.FirewalldLeads(ctx, env):
			return "firewalld"
		}
		return ""
	}
)

func newHostSSHCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "ssh",
		Short: "Show how the SSH server lets people log in and its ports (needs root)",
		Long: "Shows the settings the SSH server uses to let people log in, as 'sshd -T' reports them, and whether they\n" +
			"amount to keys only and no login as root. It also shows the ports SSH listens on, whether they differ from\n" +
			"port 22, which firewall qhost leads (firewall_leads: ufw or firewalld, empty\n" +
			"for none or another one), the port this SSH login came in on (0 when unknown), and a free port between 10000 and 32767 to move SSH to, chosen at random and no well-known port.\n" +
			"A change of ssh.port that waits for its confirmation shows with its journal id and new port (port_trial_id,\n" +
			"port_trial; empty and 0 when none waits). ssh_external says who can reach SSH from the network: everyone, vpn (qhost closed it to\n" +
			"the network of the VPN, named in vpn_network) or empty when unknown or the host has no VPN; ssh_close_id is the change of\n" +
			"ssh.close-external that waits for its confirmation.\n" +
			"Reading them needs root. It changes nothing; the actions ssh.harden, ssh.port and ssh.port-finish of\n" +
			"'qhost host apply' change them (see 'qhost help host-admin').",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host ssh"); err != nil {
				return err
			}
			e, err := sshEffective(c.Context())
			if err != nil {
				return hostError("host ssh", err)
			}
			ports := make([]string, len(e.Ports))
			for i, p := range e.Ports {
				ports[i] = strconv.Itoa(p)
			}
			suggested, _ := suggestSSHPort()
			led := sshLedFirewall(c.Context())
			loginPort, _ := callerLoginPort()
			trialID, trial := sshPortTrial()
			external, network := sshExternalState(c.Context())
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "password_authentication", Value: e.PasswordAuthentication},
				{Name: "kbd_interactive_authentication", Value: e.KbdInteractiveAuthentication},
				{Name: "permit_root_login", Value: e.PermitRootLogin},
				{Name: "pubkey_authentication", Value: e.PubkeyAuthentication},
				{Name: "hardened", Value: e.Hardened()},
				{Name: "ports", Value: listValue(program.Format(), ports)},
				{Name: "port_changed", Value: e.PortChanged()},
				{Name: "suggested_port", Value: suggested},
				{Name: "ufw_leads", Value: led == "ufw"},
				{Name: "firewall_leads", Value: led},
				{Name: "login_port", Value: loginPort},
				{Name: "port_trial_id", Value: trialID},
				{Name: "port_trial", Value: trial},
				{Name: "ssh_external", Value: string(external)},
				{Name: "vpn_network", Value: network},
				{Name: "ssh_close_id", Value: sshCloseTrialID()},
			}})
		},
	}
}

// sshExternalState is who can reach SSH from the network and the network of the VPN of this host, as ssh.close-external sees them.
var sshExternalState = func(ctx context.Context) (hostchange.SSHExternal, string) {
	return hostchange.DefaultVPNHost().SSHExternalState(ctx)
}

// sshCloseTrialID is the journal id of the closing of SSH that waits for its confirmation, empty when none waits.
func sshCloseTrialID() string {
	j, err := changeEnv.openJournal()
	if err != nil {
		return ""
	}
	entries, err := j.List()
	if err != nil {
		return ""
	}
	e, _ := hostchange.SSHCloseTrial(entries)
	return e.ID
}

// sshPortTrial is the change of ssh.port in the journal that waits for its confirmation: its journal id and new port,
// empty and 0 when none waits or the journal cannot be read.
func sshPortTrial() (string, int) {
	j, err := changeEnv.openJournal()
	if err != nil {
		return "", 0
	}
	entries, err := j.List()
	if err != nil {
		return "", 0
	}
	e, ok := hostchange.PortTrial(entries)
	if !ok || len(e.Args) != 1 {
		return "", 0
	}
	port, err := strconv.Atoi(e.Args[0])
	if err != nil {
		return "", 0
	}
	return e.ID, port
}
