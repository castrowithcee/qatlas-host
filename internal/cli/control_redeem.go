package cli

import (
	"bufio"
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

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

func newControlRedeemCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "redeem [--stdin]",
		Short: "Couple this host to another host with a token from 'qhost control invite' (needs root)",
		Long: "Pastes the token of another host to couple this host to it as a control station. The token is read from the\n" +
			"terminal without echo, or with --stdin as one line from a program; it is never an argument, because arguments\n" +
			"show in the shell history and in the process list. The host service of this host checks the form and the end of\n" +
			"the token with its clock, makes its own SSH key on first use, connects to the address and SSH port of the token\n" +
			"with the single-use key of the token, as " + control.StationUser + " or, for the role propose, " + control.StationProposeUser + ", and\n" +
			"accepts only the host key named in the token: another key stops it before anything is sent. It then sends the\n" +
			"public half of its own key and that of a second key for the backup keys, and nothing else. When the invitation\n" +
			"allows it, the other host encrypts the keys of its backup targets to the second key, so that this host keeps them\n" +
			"for the day the other host is lost; keeps_backup_keys in the result says whether it does. To change that, couple\n" +
			"again with a new token. Only when the other host has registered the key does this host keep the\n" +
			"pairing: address, port, host key, id, role and time, no secret. The token and the single-use key are kept\n" +
			"nowhere and never logged. The action log of this host records the result and the id. A token works once and for\n" +
			"a short time; for a second try, make a new token on the other host. An agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("control redeem"); err != nil {
				return err
			}
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "coupling to a host is for a person, not for an agent",
					NextStep: "Ask the person who runs this host to run 'sudo qhost control redeem'."}
			}
			return redeem(c, program, state, secrets, stdin)
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, "read the token as one line from standard input instead of the terminal; refused when standard input is a terminal")
	return cmd
}

func redeem(c *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor, stdin bool) error {
	read := func() ([]string, error) { return readVaultSecrets(c, false, secretPrompt{text: "Pairing token"}) }
	if stdin {
		read = readTokenStdin
	}
	values, err := read()
	if err != nil {
		var f *cli.Failure
		if errors.As(err, &f) && errors.Is(f.Cause, vault.ErrNoTerminal) {
			return usageFailure("the token is asked from a person at a terminal, and none is attached",
				"Run the command at a terminal, or pipe the token in with --stdin.")
		}
		return err
	}
	secrets.Add(values...)
	var res control.RedeemResult
	err = callFor(c.Context(), control.RedeemTimeout, hostEndpoint(), control.ControlRedeemCommand, control.RedeemArgs{Token: values[0]}, &res)
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	if err != nil {
		return redeemFailure(err, values[0])
	}
	fmt.Fprintf(c.ErrOrStderr(), "Coupled with %s port %d as the station %s.\n", res.Address, res.Port, res.ID)
	kept := "This host keeps no backup keys of that host: its invitation does not allow it, or its version is too old for it."
	if res.KeepsBackupKeys {
		kept = "This host keeps the keys of the backup targets of that host."
	}
	fmt.Fprintln(c.ErrOrStderr(), kept)
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "address", Value: res.Address},
		{Name: "port", Value: res.Port}, {Name: "id", Value: res.ID}, {Name: "role", Value: res.Role},
		{Name: "host_key_type", Value: res.KeyType}, {Name: "host_key_fingerprint", Value: res.Fingerprint},
		{Name: "keeps_backup_keys", Value: res.KeepsBackupKeys}}})
}

const newToken = "Make a new token on the other host with 'sudo qhost control invite' and redeem it within its time."

// redeemFailure names what happened and the next step; a code of another command is left to hostFailure.
func redeemFailure(err error, token string) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return hostFailure(err)
	}
	f := &cli.Failure{Code: output.CodeRuntime, Message: remote.Message, Cause: err}
	switch remote.Code {
	case control.CodeTokenInvalid:
		f.Code, f.Usage = output.CodeUsage, true
		f.NextStep = "Copy the whole token again from the other host and paste it. If it still fails, make a new token there."
	case control.CodeTokenExpired, control.CodeNoInvitation:
		f.NextStep = "The token was used already, has ended or was taken back. " + newToken
	case control.CodeHostKeyMismatch:
		f.Code = output.CodeAuth
		f.NextStep = "Do not connect to this host. Check that the address of the token is the host you meant and that its host key " +
			"is the one in the token ('ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub' on that host); something else may answer there."
	case control.CodePairUnreachable:
		f.Code = output.CodeUnreachable
		f.NextStep = "Check that this host reaches the address and SSH port of the token and that the token is still valid. " + newToken
	case control.CodePairRefused:
		f.NextStep = newToken
	case control.CodePairUnclear:
		f.NextStep = unclearNextStep(token)
	default:
		return hostFailure(err)
	}
	return f
}

// unclearNextStep sends the person to the other host, which knows whether it paired.
func unclearNextStep(token string) string {
	id := "<id>"
	if t, err := pairtoken.Decode(token); err == nil {
		id = t.ID
	}
	return "The other host may be paired although this host kept nothing. On that host run 'qhost control list': if the station " + id +
		" is listed, remove it with 'sudo qhost control remove " + id + "' and invite again; if not, " + newToken
}

// readTokenStdin reads the token as one line from standard input. Unlike a secret of the vault it needs no person
// at a terminal: root couples the host, and a script of root may hand the token over.
func readTokenStdin() ([]string, error) {
	in := stdinStream()
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		return nil, usageFailure("--stdin reads what a program hands over, not what a person types",
			"Run the command without --stdin to be asked at the terminal.")
	}
	line, err := bufio.NewReader(io.LimitReader(in, pairtoken.MaxSize+2)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read from standard input", NextStep: "Run the command again.", Cause: err}
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, usageFailure("standard input must hold the token on one line", "Hand over the token as one line.")
	}
	return []string{line}, nil
}
