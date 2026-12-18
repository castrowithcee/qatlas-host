package controlcli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
)

func newPassphraseCommand(program *cobracli.Program, env Env) *cobra.Command {
	var useRecovery bool
	cmd := &cobra.Command{
		Use:   "passphrase [--recovery-key]",
		Short: "Change the passphrase of your own control station, which keeps its keys and its coupled hosts in your home folder",
		Long: "passphrase asks at the terminal, without echo, for the current passphrase, or with --recovery-key for the recovery key\n" +
			"(a forgotten passphrase), then twice for the new passphrase. The recovery key stays valid. It works on the own\n" +
			"control station of the person who runs it, without root, and never on the control station of a host service. Neither\n" +
			"the passphrase nor the recovery key is an argument, an environment variable or standard input; an agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if env.agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "the passphrase of a person is not for an agent",
					NextStep: "Ask the person who owns this computer to run 'qhost control passphrase'."}
			}
			if env.euid() == 0 {
				return clitext.UsageFailure("the control station of the host service has no passphrase; this is for the own control station of a user",
					"Run the command as your own user, without sudo.")
			}
			dir, err := env.dir()
			if err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the home folder is not known: " + err.Error(), NextStep: "Set HOME and run the command again.", Cause: err}
			}
			o := &own{env: env, dir: dir}
			defer o.Close()
			state, err := o.begin(c)
			if err != nil {
				return err
			}
			if state == vault.StateAbsent {
				return &cli.Failure{Code: output.CodeNotFound, Message: "this computer has no control station of its own yet",
					NextStep: "'qhost control redeem' makes it when you couple a host."}
			}
			return changePassphrase(c, program, o, useRecovery)
		},
	}
	cmd.Flags().BoolVar(&useRecovery, "recovery-key", false, "give the recovery key instead of the current passphrase")
	return cmd
}

func changePassphrase(c *cobra.Command, program *cobracli.Program, o *own, useRecovery bool) error {
	prompt := "Current passphrase"
	if useRecovery {
		prompt = "Recovery key"
	}
	current, err := o.ask(prompt)
	if err != nil {
		return err
	}
	next, err := o.askNew()
	if err != nil {
		return err
	}
	if useRecovery {
		err = o.station.ResetPassphrase(current, next)
	} else {
		err = o.station.ChangePassphrase(current, next)
	}
	if err != nil {
		return o.Failure(err)
	}
	_, _ = c.ErrOrStderr().Write([]byte("The passphrase is changed. The recovery key stays valid.\n"))
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "result", Value: "changed"}}})
}
