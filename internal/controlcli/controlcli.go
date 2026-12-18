// Package controlcli holds the commands of 'qhost control' that a control station runs: redeem, hosts, group, rekey,
// propose, proposals, withdraw and backup-keys. They ask a Backend, the host service of this host or the own control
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
	// Open makes the backend ready.
	Open(ctx context.Context, first bool) error
	// Close ends what Open started.
	Close()
}

// Terminal is where a person types. Tests and the host replace its parts.
type Terminal struct {
	// Secret reads a line at the terminal without echo, with vault.ErrNoTerminal when none is attached.
	Secret func(prompt string) (string, error)
	// Stdin is standard input.
	Stdin func() io.Reader
	// IsTerminal says f is a terminal.
	IsTerminal func(f *os.File) bool
	// Controlling says the process has a terminal of its own.
	Controlling func() bool
}

// DefaultTerminal is the terminal of the process.
func DefaultTerminal() Terminal {
	return Terminal{Secret: vault.ReadPassphrase, Stdin: func() io.Reader { return os.Stdin }, IsTerminal: isTerminal, Controlling: controllingTerminal}
}

// Env is what the commands get from the program that holds them.
type Env struct {
	// Choose returns the backend that answers the command called name, such as "hosts", without starting it.
	Choose   func(c *cobra.Command, name string) (Backend, error)
	Secrets  *redact.Redactor
	Terminal Terminal
}

// Commands are the commands of a control station, to add to 'qhost control'.
func Commands(program *cobracli.Program, env Env) []*cobra.Command {
	return []*cobra.Command{newRedeemCommand(program, env), newHostsCommand(program, env), newRekeyCommand(program, env),
		newBackupKeysCommand(program, env), newGroupCommand(program, env), newProposeCommand(program, env), newProposalsCommand(program, env),
		newWithdrawCommand(program, env)}
}

// open chooses the backend of the command called name and checks who may run it. The caller closes it.
func (e Env) open(c *cobra.Command, name, action string, root bool) (Backend, error) {
	b, err := e.Choose(c, name)
	if err != nil {
		return nil, err
	}
	if err := b.Allow(action, root); err != nil {
		return nil, err
	}
	return b, nil
}

// onThisHost says in the text of a command what holds for the own station of a person: no sudo and no service. A command
// that runs on a coupled host keeps its sudo, so only what runs here is named.
func onThisHost(b Backend, text string) string {
	if !b.Own() {
		return text
	}
	return ownText.Replace(text)
}

var ownText = strings.NewReplacer(
	"'sudo qhost control redeem'", "'qhost control redeem'",
	"'sudo qhost control rekey'", "'qhost control rekey'",
	"'sudo qhost control group set'", "'qhost control group set'",
	"'sudo qhost control backup-keys'", "'qhost control backup-keys'",
)
