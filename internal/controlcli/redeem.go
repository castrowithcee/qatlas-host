package controlcli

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
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

func newRedeemCommand(program *cobracli.Program, env Env) *cobra.Command {
	var stdin bool
	var flags relayFlags
	cmd := &cobra.Command{
		Use:   "redeem [--stdin] [--relay-person <person> --relay-machine <machine> [--relay-service <service>] [--relay-only]]",
		Short: "Couple this host to another host with a token from 'qhost control invite' (needs root, but not for your own control station)",
		Long: "Pastes the token of another host to couple this host, or your own control station, to it. The token is read from the\n" +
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
			"a short time; for a second try, make a new token on the other host. An agent cannot run it.\n\n" +
			"A host that this one does not reach directly, for example behind a home router, is coupled and reached over qrelay:\n" +
			"--relay-person and --relay-machine name it there. " + routeNote + "\n" +
			"'sudo qhost control route set' changes the ways later." + ownHelp,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			relay, err := flags.relay(c)
			if err != nil {
				return err
			}
			if flags.only && relay == nil {
				return clitext.UsageFailure("--relay-only needs the way over qrelay", "Give --relay-person and --relay-machine as well.")
			}
			b, err := env.open(c, "redeem", "control redeem", true)
			if err != nil {
				return err
			}
			defer b.Close()
			if program.Agent() {
				return &cli.Failure{Code: output.CodePermission, Message: "coupling to a host is for a person, not for an agent",
					NextStep: onThisHost(b, "Ask the person who runs this host to run 'sudo qhost control redeem'.")}
			}
			if err := b.Open(c, true); err != nil {
				return err
			}
			return redeem(c, program, env, b, stdin, control.RedeemArgs{Relay: relay, RelayOnly: flags.only})
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, "read the token as one line from standard input instead of the terminal; refused when standard input is a terminal")
	flags.add(cmd, "do not use the address in the token, only qrelay; for an address that does not lead to the host from here")
	return cmd
}

func redeem(c *cobra.Command, program *cobracli.Program, env Env, b Backend, stdin bool, args control.RedeemArgs) error {
	read := func() (string, error) { return env.readSecret(c.Context(), b.Own(), "Pairing token") }
	if stdin {
		read = env.readTokenStdin
	}
	token, err := read()
	if err != nil {
		var f *cli.Failure
		if errors.As(err, &f) && errors.Is(f.Cause, vault.ErrNoTerminal) {
			return clitext.UsageFailure("the token is asked from a person at a terminal, and none is attached",
				"Run the command at a terminal, or pipe the token in with --stdin.")
		}
		return err
	}
	env.Secrets.Add(token)
	args.Token = token
	var res control.RedeemResult
	if err = b.Run(c.Context(), control.RedeemTimeout, control.ControlRedeemCommand, args, &res); err != nil {
		return redeemFailure(b, err, token)
	}
	where := fmt.Sprintf("%s port %d", res.Address, res.Port)
	if res.Address == "" {
		where = res.Name + " over qrelay"
	}
	fmt.Fprintf(c.ErrOrStderr(), "Coupled with %s as the station %s.\n", where, res.ID)
	kept := "This host keeps no backup keys of that host: its invitation does not allow it, or its version is too old for it."
	if res.KeepsBackupKeys {
		kept = "This host keeps the keys of the backup targets of that host."
	}
	fmt.Fprintln(c.ErrOrStderr(), kept)
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "address", Value: res.Address},
		{Name: "port", Value: res.Port}, {Name: "id", Value: res.ID}, {Name: "role", Value: res.Role},
		{Name: "host_key_type", Value: res.KeyType}, {Name: "host_key_fingerprint", Value: res.Fingerprint},
		{Name: "keeps_backup_keys", Value: res.KeepsBackupKeys}, {Name: "name", Value: res.Name}, {Name: "relay", Value: relayCell(res.Relay)}}})
}

const newToken = "Make a new token on the other host with 'sudo qhost control invite' and redeem it within its time."

// redeemFailure names what happened and the next step; a code of another command is left to the backend.
func redeemFailure(b Backend, err error, token string) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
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
	case control.CodeRouteInvalid:
		f.Code, f.Usage = output.CodeUsage, true
		f.NextStep = "Nothing was sent, so the token still works. 'qrelay right list' shows the names in qrelay."
	default:
		r, ok := relaySteps[remote.Code]
		if !ok {
			return b.Failure(err)
		}
		f.Code, f.NextStep = r.code, onThisHost(b, r.next)+" Nothing was sent, so the token still works within its time."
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

// readSecret asks a person at the terminal for one value without echo. The own station asks so that Ctrl-C ends the question.
func (e Env) readSecret(ctx context.Context, own bool, what string) (string, error) {
	prompt := what + " (input is hidden): "
	read := e.Terminal.Secret
	if own {
		read = func(prompt string) (string, error) { return e.Terminal.Hidden(ctx, prompt) }
	}
	v, err := read(prompt)
	if err != nil {
		return "", noTerminalFailure(err)
	}
	if v == "" {
		return "", clitext.UsageFailure("the entry is empty", "Run the command again and enter a value.")
	}
	return v, nil
}

func noTerminalFailure(err error) error {
	if errors.Is(err, vault.ErrNoTerminal) {
		return &cli.Failure{Code: output.CodeUsage, Usage: true, Cause: err,
			Message:  "the vault asks a person at a terminal, and none is attached",
			NextStep: "Run the command at a terminal, for example over SSH, or use 'qhost tui' (Settings > Host channels)."}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the value from the terminal", NextStep: "Run the command again.", Cause: err}
}

// readTokenStdin reads the token as one line from standard input. Unlike a secret of the vault it needs no person
// at a terminal: root couples the host, and a script of root may hand the token over.
func (e Env) readTokenStdin() (string, error) {
	in := e.Terminal.Stdin()
	if f, ok := in.(*os.File); ok && e.Terminal.IsTerminal(f) {
		return "", clitext.UsageFailure("--stdin reads what a program hands over, not what a person types",
			"Run the command without --stdin to be asked at the terminal.")
	}
	line, err := bufio.NewReader(io.LimitReader(in, pairtoken.MaxSize+2)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", &cli.Failure{Code: output.CodeRuntime, Message: "cannot read from standard input", NextStep: "Run the command again.", Cause: err}
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", clitext.UsageFailure("standard input must hold the token on one line", "Hand over the token as one line.")
	}
	return line, nil
}
