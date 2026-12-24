// Package controlcli holds the commands of 'qhost control' that a control station runs: redeem, hosts, device, group, route,
// rekey, stacks, propose, proposals, withdraw, allowed, order, handover, move and backup-keys. They ask a Backend, the host service of this host or the own control
// station of the person, and show the same output either way. It builds for every system.
package controlcli

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/vault"
)

// Backend is what answers the commands of a control station.
type Backend interface {
	// Run runs command with args, waits at most limit and decodes the answer into result, which may be nil. An answer that
	// refuses the command is a *control.Error.
	Run(ctx context.Context, limit time.Duration, command string, args, result any) error
	// Failure turns an error of Run that the command has no words for into a diagnostic with a next step.
	Failure(err error) error
	// Allow checks that the caller may run action: root where root is set, else an administrator.
	Allow(action string, root bool) error
	// Own says the own control station of the person answers, not the host service. Its texts name no service and no sudo.
	Own() bool
	// Open makes the backend ready, for the own station asking for its passphrase at the terminal. The command that
	// couples is the one that may make the own station first.
	Open(c *cobra.Command, first bool) error
	// Close ends what Open started.
	Close()
}

// Terminal is where a person types. Tests and the host replace its parts.
type Terminal struct {
	// Secret reads a line at the terminal without echo, with vault.ErrNoTerminal when none is attached.
	Secret func(prompt string) (string, error)
	// Hidden is Secret that gives up with the error of ctx, so that Ctrl-C ends the question and gives the echo back.
	Hidden func(ctx context.Context, prompt string) (string, error)
	// Stdin is standard input.
	Stdin func() io.Reader
	// IsTerminal says f is a terminal.
	IsTerminal func(f *os.File) bool
	// Controlling says the process has a terminal of its own.
	Controlling func() bool
}

// DefaultTerminal is the terminal of the process.
func DefaultTerminal() Terminal {
	return Terminal{Secret: vault.ReadPassphrase, Hidden: vault.ReadHidden, Stdin: func() io.Reader { return os.Stdin },
		IsTerminal: isTerminal, Controlling: controllingTerminal}
}

// Env is what the commands get from the program that holds them.
type Env struct {
	// Service answers where the host service of qhost runs; nil in a program without it.
	Service Backend
	// Facts are what the choice between the host service and the own station reads of the machine.
	Facts Facts
	// Dir is the folder of the own station; empty is ownstation.DefaultDir.
	Dir      string
	Secrets  *redact.Redactor
	Terminal Terminal
	// Choose replaces the choice; tests set it.
	Choose func(c *cobra.Command, name string) (Backend, error)

	agent func() bool
}

// Commands are the commands of a control station, to add to 'qhost control'.
func Commands(program *cobracli.Program, env Env) []*cobra.Command {
	env.agent = program.Agent
	return []*cobra.Command{newRedeemCommand(program, env), newHostsCommand(program, env), newRekeyCommand(program, env),
		newBackupKeysCommand(program, env), newStacksCommand(program, env), newGroupCommand(program, env), newRouteCommand(program, env), newProposeCommand(program, env), newProposalsCommand(program, env),
		newDeviceCommand(program, env), newWithdrawCommand(program, env), newAllowedCommand(program, env), newOrderCommand(program, env), newHandoverCommand(program, env), newMoveCommand(program, env), newPassphraseCommand(program, env)}
}

// open chooses the backend of the command called name and checks who may run it. The caller closes it.
func (e Env) open(c *cobra.Command, name, action string, root bool) (Backend, error) {
	choose := e.choose
	if e.Choose != nil {
		choose = e.Choose
	}
	b, err := choose(c, name)
	if err != nil {
		return nil, err
	}
	if err := b.Allow(action, root); err != nil {
		return nil, err
	}
	return b, nil
}

// ownHelp ends the long help of the commands that the own control station of a user answers as well.
const ownHelp = "\n\nWhere the host service is not the control station of this computer, or there is none, your own control station answers\n" +
	"instead, without root and without sudo: its keys, the hosts it is coupled to and the backup keys it keeps lie in a vault\n" +
	"in ~/.qatlas/qhost/control that a passphrase asked at the terminal opens ('qhost control passphrase' changes it), on\n" +
	"Linux and on macOS. The interface that 'qhost' opens or the first\n" +
	"'qhost control redeem' makes it and shows its recovery key once."

// onThisHost says in the text of a command what holds for the own station of a person: no sudo and no service. A command
// that runs on a coupled host keeps its sudo, so only what runs here is named.
func onThisHost(b Backend, text string) string {
	if !b.Own() {
		return text
	}
	return ownText.Replace(text)
}

// ownText says what changes where no service runs: no sudo, no log of a service, and no round of its own, since the open
// swap of a key moves when the person asks the hosts.
var ownText = strings.NewReplacer(
	"It is moved at its next contact while the purpose area control is on, or by the next 'sudo qhost control rekey'.",
	"It is moved by the next 'qhost control hosts' or 'qhost control rekey'.",
	"They are moved at their next contact while the purpose area control is on, or by the next 'sudo qhost control rekey';",
	"They are moved by the next 'qhost control hosts' or 'qhost control rekey';",
	"Read the cause with 'journalctl -u qhost', then run 'sudo qhost control rekey' again.", "Run 'qhost control rekey' again.",
	"'sudo qhost control redeem'", "'qhost control redeem'",
	"'sudo qhost control rekey'", "'qhost control rekey'",
	"'sudo qhost control device request'", "'qhost control device request'",
	"'sudo qhost control device propose'", "'qhost control device propose'",
	"'sudo qhost control device import'", "'qhost control device import'",
	"'sudo qhost control group set'", "'qhost control group set'",
	"'sudo qhost control route set'", "'qhost control route set'",
	serviceRight, ownRight,
	"'sudo qhost control backup-keys'", "'qhost control backup-keys'",
)
