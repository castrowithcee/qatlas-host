package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newVaultRenewKeys(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "renew-keys",
		Short: "Renew the recovery key and the machine key, which ends the move to the hybrid key",
		Long: "renew-keys asks at the terminal for the passphrase and renews the keys of a vault that still holds an X25519 key\n" +
			"('qhost vault status' shows renew_keys). It replaces the recovery key and shows the new one exactly once; keep it\n" +
			"where the server does not hold it. Unless the vault is strict, it then makes a new machine key and stores it as\n" +
			"root in " + credentialsMachineKeyDoc + " as 'vault strict off' does. The old keys stop working at once.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			values, err := readVaultSecrets(c, stdin, secretPrompt{text: "Vault passphrase"})
			if err != nil {
				return err
			}
			secrets.Add(values...)
			return runVaultRenewKeys(c, program, state, values[0])
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; one line: the passphrase")
	return cmd
}

// runVaultRenewKeys replaces the recovery key, shows it, and then renews the machine key of a vault that has one.
// The recovery key is shown before a failure of the second step, since it is shown only once.
func runVaultRenewKeys(c *cobra.Command, program *cobracli.Program, state *notRunning, passphrase string) error {
	var st control.VaultStatusResult
	if err := vaultCall(c, state, control.VaultStatusCommand, nil, &st); err != nil {
		return err
	}
	var keys control.VaultKeysResult
	if err := vaultCall(c, state, control.VaultRecoveryCommand, control.VaultRecoveryArgs{Passphrase: passphrase}, &keys); err != nil {
		return err
	}
	fields := []output.Field{{Name: "recovery_key", Value: keys.RecoveryKey}}
	if !st.Strict {
		fields = append(fields, output.Field{Name: "machine_key_file", Value: machineKeyPath})
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields}); err != nil {
		return err
	}
	fmt.Fprintln(c.ErrOrStderr(), "Keep the recovery key now: it is shown only this once.")
	if st.Strict {
		return nil
	}
	var machine control.VaultKeysResult
	if err := vaultCall(c, state, control.VaultModeCommand, control.VaultModeArgs{Passphrase: passphrase}, &machine); err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Cause: err, Message: "the machine key cannot be renewed; the recovery key is renewed",
			NextStep: "Run 'sudo qhost vault strict off' to make and store a new machine key."}
	}
	return keepMachineKey(c.Context(), machine.MachineKey)
}
