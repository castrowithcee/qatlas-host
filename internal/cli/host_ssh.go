package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// sshEffective reads the settings sshd uses. Tests replace it so no real sshd is involved.
var sshEffective = hostadmin.ReadSSHEffective

func newHostSSHCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "ssh",
		Short: "Show how the SSH server lets people log in (needs root)",
		Long: "Shows the settings the SSH server uses to let people log in, as 'sshd -T' reports them, and whether they\n" +
			"amount to keys only and no login as root. Reading them needs root. It changes nothing; the action ssh.harden\n" +
			"of 'qhost host apply' changes them.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host ssh"); err != nil {
				return err
			}
			e, err := sshEffective(c.Context())
			if err != nil {
				return hostError("host ssh", err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "password_authentication", Value: e.PasswordAuthentication},
				{Name: "kbd_interactive_authentication", Value: e.KbdInteractiveAuthentication},
				{Name: "permit_root_login", Value: e.PermitRootLogin},
				{Name: "pubkey_authentication", Value: e.PubkeyAuthentication},
				{Name: "hardened", Value: e.Hardened()},
			}})
		},
	}
}
