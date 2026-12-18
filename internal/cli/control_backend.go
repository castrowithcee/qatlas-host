package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/controlcli"
)

// hostService is the host service of this host as the backend of the commands of a control station.
type hostService struct{ state *notRunning }

func (h hostService) Run(ctx context.Context, limit time.Duration, command string, args, result any) error {
	err := callFor(ctx, limit, hostEndpoint(), command, args, result)
	if errors.Is(err, client.ErrNotRunning) {
		h.state.seen = true
	}
	return err
}

func (hostService) Failure(err error) error { return hostFailure(err) }

func (hostService) Allow(action string, root bool) error {
	if root {
		return requireRoot(action)
	}
	return hostEnv.requireAdmin()
}

func (hostService) Own() bool                        { return false }
func (hostService) Open(context.Context, bool) error { return nil }
func (hostService) Close()                           {}

// controlCommands are the commands of a control station of 'qhost control'. The terminal is read through the variables
// the other commands of the vault read, so a test replaces both at once.
func controlCommands(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) []*cobra.Command {
	return controlcli.Commands(program, controlcli.Env{
		Choose:  func(*cobra.Command, string) (controlcli.Backend, error) { return hostService{state}, nil },
		Secrets: secrets,
		Terminal: controlcli.Terminal{Secret: func(prompt string) (string, error) { return vaultSecret(prompt) },
			Stdin: func() io.Reader { return stdinStream() }, IsTerminal: func(f *os.File) bool { return isTerminal(f) },
			Controlling: func() bool { return controllingTerminal() }},
	})
}
