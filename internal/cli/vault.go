package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The sources of the vault commands; tests replace them.
var (
	vaultSecret   = vault.ReadPassphrase
	vaultConfirm  = vault.ReadConfirm
	vaultTerminal = vault.Interactive
	vaultEuid     = os.Geteuid
)

// maxVaultInput bounds what --stdin reads: a few lines of text.
// credentialsMachineKeyDoc is the folder of the machine key as the help names it.
const credentialsMachineKeyDoc = "/var/lib/qhost-host/vault"

const maxVaultInput = 64 << 10

const noVaultNotice = "Note: the credentials of the host are stored without a vault, readable by the host service only. " +
	"Encrypt them with 'sudo qhost vault setup'."

const vaultStdinUsage = "read the secrets as lines from standard input instead of the terminal; for the terminal interface, which hands over what " +
	"a person pasted. Refused when standard input is a terminal"

func newVaultCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "vault",
		Short: "Manage the vault that encrypts the credentials of the host service",
		Long: "The vault encrypts the credentials of the host service, such as the secret parts of the host's notification\n" +
			"channels. By default the host service opens it itself after a restart with a machine key that only root\n" +
			"can read; in the strict way only a person opens it, with the passphrase or the recovery key. Passphrase and\n" +
			"recovery key are asked for at the terminal without echo, never as an argument or an environment variable;\n" +
			"without a terminal the commands refuse, unless --stdin says that a program hands them over. status needs no\n" +
			"sudo for an administrator in the group qhost; every other command needs sudo. See 'qhost help host-vault'.",
	}
	group.AddCommand(newVaultStatus(program, state), newVaultSetup(program, state, secrets), newVaultUnlock(program, state, secrets),
		newVaultStrict(program, state, secrets), newVaultPassphrase(program, state, secrets), newVaultRecovery(program, state, secrets),
		newVaultRenewKeys(program, state, secrets))
	return group
}

const (
	vaultRenewCommand = "sudo qhost vault renew-keys"
	vaultRenewNotice  = "a key of the vault is still an X25519 key; renew the keys with '" + vaultRenewCommand + "'"
)

func newVaultStatus(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether the vault is set up, open or locked",
		Long: "status shows the state of the vault: none (no vault; the credentials lie unencrypted, readable by the host service\n" +
			"only), locked or open. A locked vault shows why: strict (only a person opens it), no-machine-key, wrong-machine-key\n" +
			"or failed (the log of the host service tells why). plain counts the credentials that lie unencrypted. renew_keys is\n" +
			"true while the move of the vault to the hybrid key is open, because a key still is an X25519 key; the next step\n" +
			"then is '" + vaultRenewCommand + "'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			var res control.VaultStatusResult
			if err := vaultCall(c, state, control.VaultStatusCommand, nil, &res); err != nil {
				return err
			}
			fields := []output.Field{{Name: "state", Value: res.State}, {Name: "strict", Value: res.Strict}}
			if res.Reason != "" {
				fields = append(fields, output.Field{Name: "reason", Value: res.Reason})
			}
			fields = append(fields, output.Field{Name: "plain", Value: res.Plain}, output.Field{Name: "renew_keys", Value: res.RenewKeys})
			if res.State == control.VaultNone && res.Plain > 0 {
				fields = append(fields, output.Field{Name: "notice", Value: "credentials without a vault"})
			}
			if res.RenewKeys {
				fields = append(fields, output.Field{Name: "next_step", Value: vaultRenewNotice})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
		},
	}
}

func newVaultSetup(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var strict, stdin bool
	cmd := &cobra.Command{
		Use:   "setup [--strict]",
		Short: "Set up the vault: choose a passphrase and keep the recovery key",
		Long: "setup creates the vault, takes the credentials the host service holds into it and removes them unencrypted. It asks\n" +
			"for the passphrase twice at the terminal. The answer shows the recovery key exactly once; keep it where the\n" +
			"server does not hold it, because with it and without the passphrase the vault still opens. Without --strict\n" +
			"the host service opens the vault after a restart with a machine key that root stores in\n" +
			credentialsMachineKeyDoc + " and that no backup takes along; with --strict it\n" +
			"stays locked until a person opens it ('qhost vault unlock').",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			return runVaultSetup(c, program, state, secrets, strict, stdin)
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "only a person opens the vault after a restart; no machine key is stored")
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; one line: the passphrase")
	return cmd
}

// runVaultSetup creates the vault and stores the machine key. The recovery key is printed before a failure to store
// the machine key is reported, since it is shown only once.
func runVaultSetup(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor, strict, stdin bool) error {
	values, err := readVaultSecrets(c, stdin, secretPrompt{text: "New vault passphrase", repeat: true})
	if err != nil {
		return err
	}
	secrets.Add(values...)
	var keys control.VaultKeysResult
	if err := vaultCall(c, state, control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: values[0], Strict: strict}, &keys); err != nil {
		return err
	}
	fields := []output.Field{{Name: "state", Value: control.VaultOpen}, {Name: "strict", Value: strict},
		{Name: "recovery_key", Value: keys.RecoveryKey}}
	if !strict {
		fields = append(fields, output.Field{Name: "machine_key_file", Value: machineKeyPath})
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields}); err != nil {
		return err
	}
	fmt.Fprintln(c.ErrOrStderr(), "Keep the recovery key now: it is shown only this once.")
	if strict {
		return nil
	}
	return keepMachineKey(c.Context(), keys.MachineKey)
}

// keepMachineKey stores the machine key the service made and the drop-in that hands it to the service, or says how
// to make another.
func keepMachineKey(ctx context.Context, key string) error {
	if key == "" {
		return &cli.Failure{Code: output.CodeRuntime, Message: "the host service made no machine key",
			NextStep: "Run 'sudo qhost vault strict off' to make one."}
	}
	err := storeMachineKey(machineKeyPath, key)
	if err == nil {
		err = storeMachineKeyDropIn(ctx, machineKeyDropIn)
	}
	if err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Cause: err,
			Message:  "the machine key cannot be stored at " + machineKeyPath + " or handed to the service through " + machineKeyDropIn + ", so the vault stays locked after a restart",
			NextStep: "Fix the cause, then run 'sudo qhost vault strict off' to make and store a new machine key; or open the vault by hand after a restart."}
	}
	return nil
}

func newVaultUnlock(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var useRecovery, stdin bool
	cmd := &cobra.Command{
		Use:   "unlock [--recovery-key]",
		Short: "Open a locked vault with the passphrase or the recovery key",
		Long: "unlock asks at the terminal, without echo, for the passphrase, or with --recovery-key for the recovery key,\n" +
			"and opens the vault of the running host service. It never writes a key to the server.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			prompt := secretPrompt{text: "Vault passphrase"}
			if useRecovery {
				prompt.text = "Recovery key"
			}
			values, err := readVaultSecrets(c, stdin, prompt)
			if err != nil {
				return err
			}
			secrets.Add(values...)
			args := control.VaultUnlockArgs{Passphrase: values[0]}
			if useRecovery {
				args = control.VaultUnlockArgs{RecoveryKey: values[0]}
			}
			var res control.VaultStatusResult
			if err := vaultCall(c, state, control.VaultUnlockCommand, args, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "state", Value: res.State}, {Name: "strict", Value: res.Strict}}})
		},
	}
	cmd.Flags().BoolVar(&useRecovery, "recovery-key", false, "open with the recovery key instead of the passphrase")
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; one line: the passphrase or the recovery key")
	return cmd
}

func newVaultStrict(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "strict on|off",
		Short: "Choose how the vault opens after a restart: only by a person (on) or by the machine key (off)",
		Long: "strict on removes the machine key from the vault and deletes the stored one with its systemd drop-in: after a restart the vault stays locked\n" +
			"until a person opens it. strict off makes a new machine key and stores it as root in " + credentialsMachineKeyDoc + " and adds the drop-in\n" +
			"for qhost.service that hands it over, so the host service opens the vault itself again. Both ask for the passphrase at the terminal.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] != "on" && args[0] != "off" {
				return usageFailure("vault strict takes exactly one argument, on or off", "Run 'sudo qhost vault strict on' or 'sudo qhost vault strict off'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			strict := args[0] == "on"
			values, err := readVaultSecrets(c, stdin, secretPrompt{text: "Vault passphrase"})
			if err != nil {
				return err
			}
			secrets.Add(values...)
			var keys control.VaultKeysResult
			if err := vaultCall(c, state, control.VaultModeCommand, control.VaultModeArgs{Passphrase: values[0], Strict: strict}, &keys); err != nil {
				return err
			}
			if strict {
				if err := removeMachineKeyDropIn(c.Context(), machineKeyDropIn); err != nil {
					return &cli.Failure{Code: output.CodeRuntime, Cause: err,
						Message:  "the drop-in " + machineKeyDropIn + " cannot be removed",
						NextStep: "Delete the file and the machine key by hand, then run 'systemctl daemon-reload'."}
				}
				if err := removeMachineKey(machineKeyPath); err != nil {
					return &cli.Failure{Code: output.CodeRuntime, Cause: err,
						Message:  "the old machine key at " + machineKeyPath + " cannot be deleted; it no longer opens the vault",
						NextStep: "Delete the file by hand."}
				}
			} else if err := keepMachineKey(c.Context(), keys.MachineKey); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "strict", Value: strict}}})
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; one line: the passphrase")
	return cmd
}

func newVaultPassphrase(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var useRecovery, stdin bool
	cmd := &cobra.Command{
		Use:   "passphrase [--recovery-key]",
		Short: "Change the passphrase of the vault",
		Long: "passphrase asks at the terminal for the current passphrase, or with --recovery-key for the recovery key (a\n" +
			"forgotten passphrase), then twice for the new passphrase. The recovery key and the machine key stay valid.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			current := secretPrompt{text: "Current vault passphrase"}
			if useRecovery {
				current.text = "Recovery key"
			}
			values, err := readVaultSecrets(c, stdin, current, secretPrompt{text: "New vault passphrase", repeat: true})
			if err != nil {
				return err
			}
			secrets.Add(values...)
			args := control.VaultPassphraseArgs{Passphrase: values[0], NewPassphrase: values[1]}
			if useRecovery {
				args = control.VaultPassphraseArgs{RecoveryKey: values[0], NewPassphrase: values[1]}
			}
			if err := vaultCall(c, state, control.VaultPassphraseCommand, args, nil); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "changed", Value: true}}})
		},
	}
	cmd.Flags().BoolVar(&useRecovery, "recovery-key", false, "give the recovery key instead of the current passphrase")
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; two lines: the current passphrase or the recovery key, the new passphrase")
	return cmd
}

func newVaultRecovery(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "recovery",
		Short: "Replace the recovery key; the answer shows the new one once",
		Long: "recovery asks at the terminal for the passphrase and replaces the recovery key. The old one stops working at\n" +
			"once. The answer shows the new key exactly once; keep it where the server does not hold it.",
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
			var keys control.VaultKeysResult
			if err := vaultCall(c, state, control.VaultRecoveryCommand, control.VaultRecoveryArgs{Passphrase: values[0]}, &keys); err != nil {
				return err
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "recovery_key", Value: keys.RecoveryKey}}}); err != nil {
				return err
			}
			fmt.Fprintln(c.ErrOrStderr(), "Keep the recovery key now: it is shown only this once.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, vaultStdinUsage+"; one line: the passphrase")
	return cmd
}

// secretPrompt is one secret a vault command needs; repeat asks a second time and demands the same text.
type secretPrompt struct {
	text   string
	repeat bool
}

// readVaultSecrets reads one value per prompt: at the terminal without echo through the kit, which refuses when
// no terminal is attached, or with --stdin one line each from standard input, which a terminal never serves.
func readVaultSecrets(c *cobra.Command, stdin bool, prompts ...secretPrompt) ([]string, error) {
	if stdin {
		return readVaultStdin(len(prompts))
	}
	values := make([]string, 0, len(prompts))
	for _, p := range prompts {
		v, err := vaultSecret(p.text + " (input is hidden): ")
		if err == nil && p.repeat {
			var again string
			if again, err = vaultSecret("Repeat it: "); err == nil && again != v {
				return nil, usageFailure("the two entries differ", "Run the command again.")
			}
		}
		if err != nil {
			return nil, noTerminalFailure(err)
		}
		if v == "" {
			return nil, usageFailure("the entry is empty", "Run the command again and enter a value.")
		}
		values = append(values, v)
	}
	return values, nil
}

// readVaultStdin reads n non-empty lines from standard input, which a person at a terminal hands over through a
// program; the terminal itself never serves them.
func readVaultStdin(n int) ([]string, error) {
	values := make([]string, 0, n)
	in := stdinStream()
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		return nil, usageFailure("--stdin reads what a program hands over, not what a person types",
			"Run the command without --stdin to be asked at the terminal.")
	}
	// A person at a terminal hands the secret over, as through the terminal interface; a job without one
	// does not open or change the vault.
	if !controllingTerminal() {
		return nil, noTerminalFailure(vault.ErrNoTerminal)
	}
	r := bufio.NewReader(io.LimitReader(in, maxVaultInput))
	for range n {
		line, err := r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read from standard input", NextStep: "Run the command again.", Cause: err}
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if line == "" {
			return nil, usageFailure(fmt.Sprintf("standard input must hold %d non-empty line(s)", n), "Hand over one line per secret.")
		}
		values = append(values, line)
	}
	return values, nil
}

func noTerminalFailure(err error) error {
	if errors.Is(err, vault.ErrNoTerminal) {
		return &cli.Failure{Code: output.CodeUsage, Usage: true, Cause: err,
			Message:  "the vault asks a person at a terminal, and none is attached",
			NextStep: "Run the command at a terminal, for example over SSH, or use 'qhost tui' (Platform > Host channels)."}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the value from the terminal", NextStep: "Run the command again.", Cause: err}
}

// vaultCall calls the host service and gives the refusals of the vault their own words.
func vaultCall(c *cobra.Command, state *notRunning, command string, args, result any) error {
	err := credentialCall(c, state, command, args, result)
	var remote *control.Error
	var f *cli.Failure
	if err != nil && errors.As(err, &f) && errors.As(f.Cause, &remote) {
		if mapped := vaultFailure(remote); mapped != nil {
			return mapped
		}
	}
	return err
}

// vaultFailure maps the codes of the vault; nil for any other code.
func vaultFailure(remote *control.Error) error {
	switch remote.Code {
	case control.CodeVaultLocked:
		return &cli.Failure{Code: output.CodeVaultLocked, Message: remote.Message, Cause: remote,
			NextStep: "Open the vault with 'qhost vault unlock' at a terminal, or in 'qhost tui' under Platform > Host channels."}
	case control.CodeNoVault:
		return &cli.Failure{Code: output.CodeNotFound, Message: remote.Message, Cause: remote,
			NextStep: "Set the vault up with 'sudo qhost vault setup'."}
	case control.CodeVaultExists:
		return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message, Usage: true, Cause: remote,
			NextStep: "Change it with 'sudo qhost vault strict', 'sudo qhost vault passphrase' or 'sudo qhost vault recovery'."}
	case control.CodeWrongPassphrase, control.CodeWrongRecoveryKey:
		return &cli.Failure{Code: output.CodeAuth, Message: remote.Message, Cause: remote, NextStep: "Run the command again with the right one."}
	}
	return nil
}

// notifyAddVaultHelp is the paragraph of 'notify add' about the vault.
const notifyAddVaultHelp = "\n\nWithout --engine and without a vault of the host service, add run as root at a terminal first offers to set the\n" +
	"vault up (default no; declining stores the secrets unencrypted as before); without a terminal it only notes\n" +
	"that. See 'qhost help host-vault'."

// withVaultOffer makes 'notify add' on the host offer the vault before it stores the first credentials: at a
// terminal as root and without a vault it asks whether to set one up. When the credentials then stay without a
// vault, it notes that after the channel is stored. A service that cannot answer, an older one included, gives no
// offer and no note.
func withVaultOffer(add *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	run := add.RunE
	add.RunE = func(c *cobra.Command, args []string) error {
		engine, _ := c.Flags().GetString("engine")
		typ, _ := c.Flags().GetString("type")
		user, _ := c.Flags().GetString("user")
		plain := false
		if engine == "" && len(secretPrompts(control.NotifyAddArgs{Type: typ, User: user})) > 0 {
			if err := routeNotify(c, ""); err != nil {
				return err
			}
			var err error
			if plain, err = offerVault(c, program, state, secrets); err != nil {
				return err
			}
		}
		if err := run(c, args); err != nil {
			return err
		}
		if plain {
			fmt.Fprintln(c.ErrOrStderr(), noVaultNotice)
		}
		return nil
	}
	return add
}

// offerVault is for 'notify add' on the host before it stores the first credentials: at a terminal as root and
// without a vault it asks whether to set one up. It reports whether the credentials stay without a vault; a
// service that cannot answer, an older one included, gives no offer and no note.
func offerVault(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor) (plain bool, err error) {
	var st control.VaultStatusResult
	if credentialCall(c, state, control.VaultStatusCommand, nil, &st) != nil || st.State != control.VaultNone {
		return false, nil
	}
	if vaultEuid() == 0 && vaultTerminal() {
		answer, askErr := vaultConfirm("The credentials of the host are stored without encryption. Set up a vault that encrypts them now? [y/N] ")
		if askErr == nil && answer {
			return false, runVaultSetup(c, program, state, secrets, false, false)
		}
	}
	return true, nil
}
