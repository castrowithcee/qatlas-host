package cli

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
)

// mcpRiskEnv is the account the risks are read for; tests replace it.
var mcpRiskEnv = func() doctor.Env { return doctor.Env{IsRoot: func() bool { return os.Geteuid() == 0 }} }

// The codes of the risks of an account for an agent.
const (
	riskSudo         = "sudo-without-password"
	riskSudoCommands = "sudo-commands-without-password"
	riskDocker       = "docker-group"
	riskUnknown      = "sudo-unknown"
)

const practicallyRoot = "; an agent under this account is practically root"

type mcpRisk struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// mcpRisks names what gives an agent under the calling account more than qhost does. It refuses nothing.
func mcpRisks(ctx context.Context) []mcpRisk {
	r, err := mcpRiskEnv().OwnRisk(ctx)
	risks := []mcpRisk{}
	if r.Sudo {
		risks = append(risks, mcpRisk{riskSudo, "this user can run every command as root without a password" + practicallyRoot + "."})
	}
	if len(r.SudoCommands) > 0 {
		risks = append(risks, mcpRisk{riskSudoCommands, "this user can run these commands with sudo without a password, and so can an agent under this account: " +
			plainText(strings.Join(r.SudoCommands, "; ")) + "."})
	}
	if r.Docker {
		risks = append(risks, mcpRisk{riskDocker, "this user is in the group docker" + practicallyRoot + "."})
	}
	if err != nil {
		risks = append(risks, mcpRisk{riskUnknown, "it could not be checked whether this user needs a password for sudo: " + plainText(err.Error())})
	}
	return risks
}

// accessText is the state of one service for the calling user.
func accessText(err error) string {
	switch {
	case err == nil:
		return "ok"
	case isNoAccess(err):
		return codeNoAccess + ": " + noAccessMessage(err)
	case errors.Is(err, client.ErrNotRunning):
		return "not-running"
	}
	return "error: " + plainText(err.Error())
}

func newMCPCheckCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Show whether an agent under this user reaches qhost, and the risks of the account",
		Long: "check shows whether the calling user reaches the host service and the deploy service of the system engine, and\n" +
			"warns when the account gives an agent more than qhost does: sudo without a password, or membership in the group\n" +
			"docker. An agent under such an account is practically root. qhost refuses nothing because of it. The check never\n" +
			"asks for a password. Run it as the user the agent runs under.\n" +
			"A service shows ok, no-access with the reason, not-running, not-set-up or error with the reason. The exit code is\n" +
			"0 also when there is no access or a risk; a script reads the fields.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			a := readMCPAccess(c.Context())
			deploy := accessText(a.deploy)
			if a.noDeploy {
				deploy = "not-set-up"
			}
			risks := mcpRisks(c.Context())
			var value any = risks
			if !structuredFormat(program.Format()) {
				lines := make([]string, 0, len(risks))
				for _, r := range risks {
					lines = append(lines, r.Message)
				}
				value = strings.Join(lines, "\n")
				if len(risks) == 0 {
					value = "none"
				}
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "host_service", Value: accessText(a.host)}, {Name: "deploy_service", Value: deploy},
				{Name: "risks", Value: value},
			}})
		},
	}
}
