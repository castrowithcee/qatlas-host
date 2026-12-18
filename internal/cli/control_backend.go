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
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/areas"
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

func (hostService) Own() bool                       { return false }
func (hostService) Open(*cobra.Command, bool) error { return nil }
func (hostService) Close()                          {}

// controlAreaFile and controlOwnDir are the file of the purpose areas and the folder of the own control station; tests
// replace them, so that no test reads or makes a real one.
var (
	controlAreaFile = areas.FilePath
	controlOwnDir   = ""
)

// controlCommands are the commands of a control station of 'qhost control'. The terminal is read through the variables
// the other commands of the vault read, so a test replaces both at once.
func controlCommands(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) []*cobra.Command {
	facts := controlcli.HostFacts(controlAreaFile)
	facts.Euid = func() int { return hostEnv.euid() }
	return controlcli.Commands(program, controlcli.Env{
		Service: hostService{state},
		Facts:   facts,
		Dir:     controlOwnDir,
		Secrets: secrets,
		Terminal: controlcli.Terminal{Secret: func(prompt string) (string, error) { return vaultSecret(prompt) }, Hidden: vault.ReadHidden,
			Stdin: func() io.Reader { return stdinStream() }, IsTerminal: func(f *os.File) bool { return isTerminal(f) },
			Controlling: func() bool { return controllingTerminal() }},
	})
}
