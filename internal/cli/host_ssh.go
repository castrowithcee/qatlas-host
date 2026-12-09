package cli

import (
	"math/rand/v2"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// sshEffective reads the settings sshd uses, and suggestSSHPort picks a free port for SSH. Tests replace them so no
// real sshd or chance is involved.
var (
	sshEffective   = hostadmin.ReadSSHEffective
	suggestSSHPort = func() (int, error) { return hostchange.SuggestSSHPort(os.DirFS("/"), rand.IntN) }
)

func newHostSSHCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "ssh",
		Short: "Show how the SSH server lets people log in and its ports (needs root)",
		Long: "Shows the settings the SSH server uses to let people log in, as 'sshd -T' reports them, and whether they\n" +
			"amount to keys only and no login as root. It also shows the ports SSH listens on, whether they differ from\n" +
			"port 22, and a free port between 10000 and 32767 to move SSH to, chosen at random and no well-known port.\n" +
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
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "password_authentication", Value: e.PasswordAuthentication},
				{Name: "kbd_interactive_authentication", Value: e.KbdInteractiveAuthentication},
				{Name: "permit_root_login", Value: e.PermitRootLogin},
				{Name: "pubkey_authentication", Value: e.PubkeyAuthentication},
				{Name: "hardened", Value: e.Hardened()},
				{Name: "ports", Value: listValue(program.Format(), ports)},
				{Name: "port_changed", Value: e.PortChanged()},
				{Name: "suggested_port", Value: suggested},
			}})
		},
	}
}
